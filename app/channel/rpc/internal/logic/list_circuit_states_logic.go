package logic

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// ListCircuitStatesLogic 查询当前内存滑动窗口熔断器内各通道/账号的实时状态快照（支撑熔断实时监控看板）。
type ListCircuitStatesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListCircuitStatesLogic 创建熔断实时状态看板查询处理器。
func NewListCircuitStatesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCircuitStatesLogic {
	return &ListCircuitStatesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListCircuitStates 返回各通道/账号当前的熔断状态、成功率、连败数、冷却剩余秒数与半开探活进度。
func (l *ListCircuitStatesLogic) ListCircuitStates(in *pb.ListCircuitStatesReq) (*pb.ListCircuitStatesResp, error) {
	if l.svcCtx.CircuitBreaker == nil {
		return &pb.ListCircuitStatesResp{}, nil
	}
	snaps := l.svcCtx.CircuitBreaker.ListSnapshots(int64(in.BizType), in.ChannelCode, in.State)
	items := make([]*pb.CircuitStateInfo, 0, len(snaps))
	for _, s := range snaps {
		item := &pb.CircuitStateInfo{
			BizType:              int32(s.BizType),
			ChannelCode:          s.ChannelCode,
			ChannelAccountId:     uint64(s.AccountID),
			State:                string(s.State),
			RuleCode:             s.RuleCode,
			ActionType:           int32(s.ActionType),
			DegradeWeight:        s.DegradeWeight,
			Reason:               s.Reason,
			ConsecFails:          s.ConsecFails,
			SampleCount:          s.SampleCount,
			SuccessRate:          s.SuccessRate.String(),
			AvgLatencyMs:         s.AvgLatencyMs,
			CooldownRemainingSec: s.CooldownRemainSec,
			HalfOpenPassed:       s.HalfOpenPassed,
			HalfOpenTarget:       s.HalfOpenTarget,
		}
		if s.OpenedAt != nil {
			item.OpenedAt = s.OpenedAt.UTC().Format(time.RFC3339)
		}
		if s.CooldownUntil != nil {
			item.CooldownUntil = s.CooldownUntil.UTC().Format(time.RFC3339)
		}
		items = append(items, item)
	}
	return &pb.ListCircuitStatesResp{Items: items}, nil
}
