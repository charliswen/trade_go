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
	if ch == "" || method == "" || currency == "" || in.ChannelAccountId == 0 ||
		in.ChannelAccountId > math.MaxInt64 || in.OperatorId > math.MaxInt64 ||
		utf8.RuneCountInString(method) > 32 || utf8.RuneCountInString(currency) > 16 {
		return nil, status.Error(codes.InvalidArgument, "valid channel_code, channel_account_id, method_code and currency are required")
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > 512 {
		return nil, status.Error(codes.InvalidArgument, "reason must not exceed 512 characters")
	}
	if reason == "" {
		reason = "人工切换熔断状态至 " + string(state)
	}
	accountID := int64(in.ChannelAccountId)
	acc, err := l.svcCtx.AccountModel.FindOne(l.ctx, accountID)
	if errors.Is(err, model.ErrNotFound) || err == nil && normalizeCircuitFilter(acc.ChannelCode) != ch {
		return nil, status.Error(codes.NotFound, "channel account not found for channel_code")
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load channel account: %v", err)
	}
	specs, err := loadCircuitSpecs(l.ctx, l.svcCtx.ConfigCache, int64(in.BizType))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load matched circuit rules: %v", err)
	}
	rule := governor.MatchCircuitRule(specs, int64(in.BizType), ch, accountID)
	if rule == nil {
		fallback := defaultGlobalCircuitSpec()
		rule = &fallback
	}
	recoverAccount := false
	if state == governor.CircuitClosed && in.RecoverAccountStatus && acc.Status == 2 {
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
		State: state, CooldownSeconds: rule.CooldownSeconds, HalfOpenProbes: rule.HalfOpenProbes,
		RecoverRate: rule.RecoverRate, Reason: reason,
	}
	tr := cmd.Apply(l.svcCtx.CircuitBreaker)
	tr.RuleCode = rule.RuleCode
	if err := governor.BroadcastCircuitState(l.ctx, l.svcCtx.CacheManager, cmd); err != nil {
		l.Errorf("broadcast manual circuit state: %v", err)
	}
	data := circuitAuditData(tr, acc.AccountCode)
	data["recover_account_status"] = recoverAccount
	after, _ := json.Marshal(data)
	if _, err := l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
		TargetType: 5, TargetId: accountID, ChannelCode: ch, Action: circuitAuditAction(state),
		AfterData: nullString(string(after)), TriggerSource: 2, OperatorId: int64(in.OperatorId), Reason: reason,
	}); err != nil {
		l.Errorf("audit manual circuit state: %v", err)
	}
	return &pb.SetCircuitStateResp{PreviousState: string(tr.FromState), CurrentState: string(tr.ToState)}, nil
}
