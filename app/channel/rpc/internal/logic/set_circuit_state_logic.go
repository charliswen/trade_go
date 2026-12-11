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

// SetCircuitStateLogic 支持运营后台手动切换指定通道/账号的熔断状态（CLOSED 恢复 / OPEN 手动熔断 / HALF_OPEN 手动半开探活）。
type SetCircuitStateLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSetCircuitStateLogic 创建手动熔断状态操控处理器。
func NewSetCircuitStateLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SetCircuitStateLogic {
	return &SetCircuitStateLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SetCircuitState 执行人工熔断/半开/恢复状态切换，并同步落库审计日志以便切换事件页完整追踪。
func (l *SetCircuitStateLogic) SetCircuitState(in *pb.SetCircuitStateReq) (*pb.SetCircuitStateResp, error) {
	if in.BizType != 1 && in.BizType != 2 {
		return nil, status.Error(codes.InvalidArgument, "biz_type must be 1 or 2")
	}
	chCode := strings.TrimSpace(in.ChannelCode)
	if chCode == "" && in.ChannelAccountId == 0 {
		return nil, status.Error(codes.InvalidArgument, "channel_code or channel_account_id is required")
	}
	target := governor.CircuitState(strings.ToUpper(strings.TrimSpace(in.TargetState)))
	if target != governor.CircuitClosed && target != governor.CircuitOpen && target != governor.CircuitHalfOpen {
		return nil, status.Errorf(codes.InvalidArgument, "target_state must be CLOSED, OPEN, or HALF_OPEN, got %q", in.TargetState)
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

	prevState := string(governor.CircuitClosed)
	if l.svcCtx.CircuitBreaker != nil {
		tr := l.svcCtx.CircuitBreaker.ForceState(
			int64(in.BizType),
			chCode,
			int64(in.ChannelAccountId),
			target,
			in.CooldownSeconds,
			in.HalfOpenProbes,
			strings.TrimSpace(in.Reason),
		)
		if tr.FromState != "" {
			prevState = string(tr.FromState)
		}
	}

	// 人工恢复为 CLOSED 且勾选恢复账号状态时，将数据库熔断降级态（status=2）恢复为启用态（status=1）
	if target == governor.CircuitClosed && in.RecoverAccountStatus && acc != nil && acc.Status == 2 {
		acc.Status = 1
		if err := l.svcCtx.AccountModel.Update(l.ctx, acc); err != nil {
			return nil, status.Errorf(codes.Internal, "recover account status failed: %v", err)
		}
		if l.svcCtx.ConfigCache != nil {
			_ = l.svcCtx.ConfigCache.InvalidateAccount(l.ctx, acc.AccountCode, "manual_circuit_recover")
		}
	}

	action := "CIRCUIT_RECOVER"
	switch target {
	case governor.CircuitOpen:
		action = "CIRCUIT_OPEN"
	case governor.CircuitHalfOpen:
		action = "CIRCUIT_HALF_OPEN"
	}

	if l.svcCtx.AuditLogModel != nil {
		afterSnap, _ := json.Marshal(map[string]any{
			"biz_type":               in.BizType,
			"channel_code":           chCode,
			"channel_account_id":     in.ChannelAccountId,
			"previous_state":         prevState,
			"current_state":          string(target),
			"cooldown_seconds":       in.CooldownSeconds,
			"half_open_probes":       in.HalfOpenProbes,
			"recover_account_status": in.RecoverAccountStatus,
		})
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      int64(in.ChannelAccountId),
			ChannelCode:   chCode,
			Action:        action,
			AfterData:     nullString(string(afterSnap)),
			TriggerSource: 2, // 2: 运营人工
			OperatorId:    int64(in.OperatorId),
			Reason:        strings.TrimSpace(in.Reason),
		})
	}

	return &pb.SetCircuitStateResp{
		PreviousState: prevState,
		CurrentState:  string(target),
	}, nil
}
