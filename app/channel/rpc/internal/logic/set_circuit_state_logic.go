package logic

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/governor"
	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// SetCircuitStateLogic 执行四维人工状态切换并同步其他副本。
type SetCircuitStateLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSetCircuitStateLogic 创建人工熔断切换处理器。
func NewSetCircuitStateLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SetCircuitStateLogic {
	return &SetCircuitStateLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}

// SetCircuitState 按当前匹配规则设置人工状态，按需恢复 MID 并记录审计。
func (l *SetCircuitStateLogic) SetCircuitState(in *pb.SetCircuitStateReq) (*pb.SetCircuitStateResp, error) {
	state := governor.CircuitState(normalizeCircuitFilter(in.TargetState))
	ch, method, currency := normalizeCircuitFilter(in.ChannelCode), normalizeCircuitFilter(in.MethodCode), normalizeCircuitFilter(in.Currency)
	if in.BizType != 1 && in.BizType != 2 {
		return nil, status.Error(codes.InvalidArgument, "biz_type must be 1 or 2")
	}
	if !validCircuitState(state) {
		return nil, status.Error(codes.InvalidArgument, "target_state must be OPEN, HALF_OPEN or CLOSED")
	}
	if (method == "") != (currency == "") || (ch == "" && in.ChannelAccountId == 0) ||
		(method != "" && in.ChannelAccountId == 0) ||
		in.ChannelAccountId > math.MaxInt64 || in.OperatorId > math.MaxInt64 ||
		utf8.RuneCountInString(method) > 32 || utf8.RuneCountInString(currency) > 16 {
		return nil, status.Error(codes.InvalidArgument, "valid channel scope and paired method_code and currency are required")
	}
	if in.CooldownSeconds < 0 || in.HalfOpenProbes < 0 {
		return nil, status.Error(codes.InvalidArgument, "cooldown_seconds and half_open_probes must be nonnegative")
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > 512 {
		return nil, status.Error(codes.InvalidArgument, "reason must not exceed 512 characters")
	}
	if reason == "" {
		reason = "人工切换熔断状态至 " + string(state)
	}
	accountID := int64(in.ChannelAccountId)
	var acc *model.TChannelAccount
	var accountCode string
	if accountID > 0 && l.svcCtx.AccountModel != nil {
		loaded, err := l.svcCtx.AccountModel.FindOne(l.ctx, accountID)
		switch {
		case errors.Is(err, model.ErrNotFound):
			return nil, status.Error(codes.NotFound, "channel account not found")
		case err != nil:
			return nil, status.Errorf(codes.Internal, "load channel account: %v", err)
		}
		acc = loaded
		actualChannel := normalizeCircuitFilter(acc.ChannelCode)
		if ch != "" && ch != actualChannel {
			return nil, status.Error(codes.NotFound, "channel account not found for channel_code")
		}
		ch, accountCode = actualChannel, acc.AccountCode
	} else if ch == "" || method != "" {
		return nil, status.Error(codes.FailedPrecondition, "channel account lookup is unavailable")
	}

	var specs []governor.CircuitRuleSpec
	if l.svcCtx.ConfigCache != nil {
		var err error
		specs, err = loadCircuitSpecs(l.ctx, l.svcCtx.ConfigCache, int64(in.BizType))
		if err != nil {
			return nil, status.Errorf(codes.Internal, "load matched circuit rules: %v", err)
		}
	}
	rule := governor.MatchCircuitRule(specs, int64(in.BizType), ch, accountID)
	if rule == nil {
		fallback := defaultGlobalCircuitSpec()
		rule = &fallback
	}
	cooldown, probes := rule.CooldownSeconds, rule.HalfOpenProbes
	if method == "" {
		// 旧维度保留原有的人工覆盖参数及默认值。
		cooldown, probes = 300, 3
	}
	if in.CooldownSeconds > 0 {
		cooldown = in.CooldownSeconds
	}
	if in.HalfOpenProbes > 0 {
		probes = in.HalfOpenProbes
	}
	if l.svcCtx.CircuitBreaker == nil {
		return nil, status.Error(codes.FailedPrecondition, "channel circuit breaker is unavailable")
	}
	recoverAccount := false
	if state == governor.CircuitClosed && in.RecoverAccountStatus && acc != nil && acc.Status == 2 {
		var err error
		recoverAccount, err = l.svcCtx.AccountModel.RecoverCircuitStatus(l.ctx, acc)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "recover channel account status: %v", err)
		}
		if recoverAccount && l.svcCtx.ConfigCache != nil {
			if err := l.svcCtx.ConfigCache.InvalidateAccount(l.ctx, acc.AccountCode, "manual_circuit_recover"); err != nil {
				l.Errorf("broadcast channel account status change: %v", err)
			}
		}
	}
	cmd := governor.CircuitStateCommand{
		BizType: int64(in.BizType), ChannelCode: ch, AccountID: accountID, MethodCode: method, Currency: currency,
		State: state, CooldownSeconds: cooldown, HalfOpenProbes: probes,
		RecoverRate: rule.RecoverRate, Reason: reason,
	}
	tr := cmd.Apply(l.svcCtx.CircuitBreaker)
	tr.RuleCode = rule.RuleCode
	if err := governor.BroadcastCircuitState(l.ctx, l.svcCtx.CacheManager, cmd); err != nil {
		l.Errorf("broadcast manual circuit state: %v", err)
	}
	data := circuitAuditData(tr, accountCode)
	data["recover_account_status"] = recoverAccount
	data["cooldown_seconds"], data["half_open_probes"] = cooldown, probes
	after, _ := json.Marshal(data)
	if l.svcCtx.AuditLogModel != nil {
		if _, err := l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType: 5, TargetId: accountID, ChannelCode: ch, Action: circuitAuditAction(state),
			AfterData: nullString(string(after)), TriggerSource: 2, OperatorId: int64(in.OperatorId), Reason: reason,
		}); err != nil {
			l.Errorf("audit manual circuit state: %v", err)
		}
	}
	return &pb.SetCircuitStateResp{PreviousState: string(tr.FromState), CurrentState: string(tr.ToState)}, nil
}
