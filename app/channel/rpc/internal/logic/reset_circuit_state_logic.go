package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/governor"
	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// ResetCircuitStateLogic 负责运营后台人工解除指定通道/子商户账号的熔断状态，并可选同步恢复数据库 MID 状态。
type ResetCircuitStateLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewResetCircuitStateLogic 创建人工熔断恢复处理器。
func NewResetCircuitStateLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ResetCircuitStateLogic {
	return &ResetCircuitStateLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ResetCircuitState 清除熔断器状态（恢复为 CLOSED）并记录人工恢复审计日志。
func (l *ResetCircuitStateLogic) ResetCircuitState(in *pb.ResetCircuitStateReq) (*pb.ResetCircuitStateResp, error) {
	if in.BizType != 1 && in.BizType != 2 {
		return nil, status.Error(codes.InvalidArgument, "biz_type must be 1 or 2")
	}
	chCode := strings.TrimSpace(in.ChannelCode)
	if chCode == "" && in.ChannelAccountId == 0 {
		return nil, status.Error(codes.InvalidArgument, "channel_code or channel_account_id is required")
	}

	var acc *model.TChannelAccount
	if in.ChannelAccountId > 0 && l.svcCtx.AccountModel != nil {
		loaded, err := l.svcCtx.AccountModel.FindOne(l.ctx, int64(in.ChannelAccountId))
		if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "load channel account failed: %v", err)
		}
		acc = loaded
		if acc != nil && chCode == "" {
			chCode = acc.ChannelCode
		}
	}

	method, currency := normalizeCircuitFilter(in.MethodCode), normalizeCircuitFilter(in.Currency)
	if (method == "") != (currency == "") {
		return nil, status.Error(codes.InvalidArgument, "method_code and currency must be provided together")
	}
	cmd := governor.CircuitStateCommand{
		BizType: int64(in.BizType), ChannelCode: chCode, AccountID: int64(in.ChannelAccountId),
		MethodCode: method, Currency: currency, Reason: strings.TrimSpace(in.Reason),
		State: governor.CircuitClosed, Reset: true,
	}

	prevState := string(governor.CircuitClosed)
	if l.svcCtx.CircuitBreaker != nil {
		tr := cmd.Apply(l.svcCtx.CircuitBreaker)
		if tr.Changed {
			prevState = string(tr.FromState)
		}
	}

	if err := governor.BroadcastCircuitState(l.ctx, l.svcCtx.CacheManager, cmd); err != nil {
		l.Errorf("broadcast circuit reset: %v", err)
	}

	// 可选将处于熔断降级（status=2）的数据库 MID 账号同步恢复为启用（status=1）并热更缓存
	if in.RecoverAccountStatus && acc != nil && acc.Status == 2 {
		recovered, err := l.svcCtx.AccountModel.RecoverCircuitStatus(l.ctx, acc)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "recover account status failed: %v", err)
		}
		if recovered && l.svcCtx.ConfigCache != nil {
			_ = l.svcCtx.ConfigCache.InvalidateAccount(l.ctx, acc.AccountCode, "manual_circuit_recover")
		}
	}

	if l.svcCtx.AuditLogModel != nil {
		accountCode := ""
		if acc != nil {
			accountCode = acc.AccountCode
		}
		afterSnap, _ := json.Marshal(map[string]any{
			"biz_type":               in.BizType,
			"channel_code":           chCode,
			"channel_account_id":     in.ChannelAccountId,
			"account_code":           accountCode,
			"method_code":            method,
			"currency":               currency,
			"previous_state":         prevState,
			"current_state":          string(governor.CircuitClosed),
			"recover_account_status": in.RecoverAccountStatus,
		})
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      int64(in.ChannelAccountId),
			ChannelCode:   chCode,
			Action:        "CIRCUIT_RECOVER",
			AfterData:     nullString(string(afterSnap)),
			TriggerSource: 2, // 2: 运营人工
			OperatorId:    int64(in.OperatorId),
			Reason:        strings.TrimSpace(in.Reason),
		})
	}

	return &pb.ResetCircuitStateResp{
		PreviousState: prevState,
		CurrentState:  string(governor.CircuitClosed),
	}, nil
}
