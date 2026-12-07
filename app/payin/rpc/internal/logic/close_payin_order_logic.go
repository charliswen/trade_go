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

// ClosePayinOrderLogic 负责将尚未进入终态的代收订单（INIT / PENDING）原子关闭为 CLOSED，并落库操作轨迹。
type ClosePayinOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewClosePayinOrderLogic 创建关单处理器。
func NewClosePayinOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ClosePayinOrderLogic {
	return &ClosePayinOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ClosePayinOrder 仅允许关闭 INIT 或 PENDING 状态的订单；已成功或已失败订单严禁被关闭。
func (l *ClosePayinOrderLogic) ClosePayinOrder(in *pb.ClosePayinOrderReq) (*pb.ClosePayinOrderResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	if orderNo == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no is required")
	}
	order, err := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, orderNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payin order not found")
		}
		return nil, status.Errorf(codes.Internal, "query payin order: %v", err)
	}

	cur := int32(order.Status)
	if cur == statemachine.OrderStatusClosed {
		return &pb.ClosePayinOrderResp{Closed: false, CurrentStatus: cur}, nil
	}
	if !statemachine.CanTransition(cur, statemachine.OrderStatusClosed) {
		return nil, status.Errorf(codes.FailedPrecondition, "cannot close payin order in status %d", cur)
	}

	updated := *order
	updated.Status = int64(statemachine.OrderStatusClosed)
	updated.FailReason = truncateStr(firstNonEmpty(strings.TrimSpace(in.Reason), "order closed"), 500)
	ok, err := l.svcCtx.OrderModel.UpdateStatusCAS(l.ctx, &updated, order.Status)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "close payin order cas: %v", err)
	}
	if !ok {
		latest, _ := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, orderNo)
		if latest != nil {
			return &pb.ClosePayinOrderResp{Closed: false, CurrentStatus: int32(latest.Status)}, nil
		}
		return &pb.ClosePayinOrderResp{Closed: false, CurrentStatus: cur}, nil
	}

	opType := int64(1)
	if in.OperatorId > 0 {
		opType = 3
	}
	appendOrderLog(l.ctx, l.svcCtx, &model.TPayinOrderLog{
		OrderNo:      order.OrderNo,
		MerchantId:   order.MerchantId,
		EventType:    int64(statemachine.EventCloseOrder),
		FromStatus:   order.Status,
		ToStatus:     int64(statemachine.OrderStatusClosed),
		ChannelCode:  order.ChannelCode,
		OperatorType: opType,
		OperatorId:   int64(in.OperatorId),
		TraceId:      strings.TrimSpace(in.TraceId),
		ResultCode:   "CLOSED",
		Remark:       updated.FailReason,
	})
	return &pb.ClosePayinOrderResp{Closed: true, CurrentStatus: statemachine.OrderStatusClosed}, nil
}
