package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/app/payout/statemachine"
)

// UpdatePayoutNotifyStatusLogic 接收 notify-rpc 回调投递终态通知，更新代付订单的 notify_status（2:通知成功 / 3:通知失败）。
type UpdatePayoutNotifyStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpdatePayoutNotifyStatusLogic 创建代付回调状态回写处理器。
func NewUpdatePayoutNotifyStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdatePayoutNotifyStatusLogic {
	return &UpdatePayoutNotifyStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdatePayoutNotifyStatus 将代付订单回调状态单调更新为成功(2)或失败(3)；若订单已处于成功态则保持幂等不回退。
func (l *UpdatePayoutNotifyStatusLogic) UpdatePayoutNotifyStatus(in *pb.UpdatePayoutNotifyStatusReq) (*pb.UpdatePayoutNotifyStatusResp, error) {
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
			return &pb.UpdatePayoutNotifyStatusResp{Updated: false}, nil
		}
		return nil, status.Errorf(codes.Internal, "query payout order for notify status: %v", err)
	}
	if int32(order.NotifyStatus) == statemachine.NotifyStatusSucceeded || int32(order.NotifyStatus) == target {
		return &pb.UpdatePayoutNotifyStatusResp{Updated: false}, nil
	}

	order.NotifyStatus = int64(target)
	if err := l.svcCtx.OrderModel.Update(l.ctx, order); err != nil {
		return nil, status.Errorf(codes.Internal, "update payout order notify_status: %v", err)
	}
	return &pb.UpdatePayoutNotifyStatusResp{Updated: true}, nil
}
