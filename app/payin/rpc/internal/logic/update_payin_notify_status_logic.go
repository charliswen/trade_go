package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
)

// UpdatePayinNotifyStatusLogic 接收 notify-rpc 回调投递终态通知，更新代收订单的 notify_status（2:通知成功 / 3:通知失败）。
type UpdatePayinNotifyStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpdatePayinNotifyStatusLogic 创建代收回调状态回写处理器。
func NewUpdatePayinNotifyStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdatePayinNotifyStatusLogic {
	return &UpdatePayinNotifyStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdatePayinNotifyStatus 将代收订单回调状态单调更新为成功(2)或失败(3)；若订单已处于成功态则保持幂等不回退。
func (l *UpdatePayinNotifyStatusLogic) UpdatePayinNotifyStatus(in *pb.UpdatePayinNotifyStatusReq) (*pb.UpdatePayinNotifyStatusResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	if orderNo == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no is required")
	}
	target := in.NotifyStatus
	if target != statemachine.NotifyStatusSucceeded && target != statemachine.NotifyStatusFailed {
		return nil, status.Errorf(codes.InvalidArgument, "invalid notify_status %d (expected 2 or 3)", target)
	}

	order, err := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, orderNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.UpdatePayinNotifyStatusResp{Updated: false}, nil
		}
		return nil, status.Errorf(codes.Internal, "query payin order for notify status: %v", err)
	}
	// 一旦订单已成功通知商户，不再降级回失败态；相同状态直接幂等跳过
	if int32(order.NotifyStatus) == statemachine.NotifyStatusSucceeded || int32(order.NotifyStatus) == target {
		return &pb.UpdatePayinNotifyStatusResp{Updated: false}, nil
	}

	order.NotifyStatus = int64(target)
	if err := l.svcCtx.OrderModel.Update(l.ctx, order); err != nil {
		return nil, status.Errorf(codes.Internal, "update payin order notify_status: %v", err)
	}
	return &pb.UpdatePayinNotifyStatusResp{Updated: true}, nil
}
