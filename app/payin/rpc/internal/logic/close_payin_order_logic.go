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

	// 资金安全红线：对已派发上游且处于 PENDING(2) 的订单，关单前必须先主动向上游查单确认尚未支付成功，
	// 防止用户刚完成支付即被平台自动关单造成长款/掉单资损。
	if cur == statemachine.OrderStatusPending && strings.TrimSpace(order.ChannelCode) != "" && l.svcCtx.ChannelRpc != nil {
		syncResp, sErr := NewSyncPayinOrderLogic(l.ctx, l.svcCtx).SyncPayinOrder(&pb.SyncPayinOrderReq{
			TraceId:     strings.TrimSpace(in.TraceId),
			OrderNo:     order.OrderNo,
			TriggerType: 1,
			OperatorId:  in.OperatorId,
		})
		if sErr != nil {
			return nil, status.Errorf(codes.Unavailable, "pre-close upstream query failed (order kept open to prevent dropped payment): %v", sErr)
		}
		if syncResp != nil && syncResp.Order != nil && syncResp.Order.Status != statemachine.OrderStatusPending && syncResp.Order.Status != statemachine.OrderStatusInit {
			return &pb.ClosePayinOrderResp{
				Closed:        syncResp.Order.Status == statemachine.OrderStatusClosed,
				CurrentStatus: syncResp.Order.Status,
			}, nil
		}
		// 查单确认仍为 PENDING 后回读最新订单快照（兼容并发回调已抢先推进）
		if latest, rErr := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, orderNo); rErr == nil && latest != nil {
			order = latest
			cur = int32(order.Status)
			if cur == statemachine.OrderStatusClosed {
				return &pb.ClosePayinOrderResp{Closed: false, CurrentStatus: cur}, nil
			}
			if !statemachine.CanTransition(cur, statemachine.OrderStatusClosed) {
				return &pb.ClosePayinOrderResp{Closed: false, CurrentStatus: cur}, nil
			}
		}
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
