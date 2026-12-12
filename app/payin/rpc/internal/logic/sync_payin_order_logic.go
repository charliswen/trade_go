package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	chpb "trade_go/app/channel/rpc/pb"
	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
)

// SyncPayinOrderLogic 主动调用 channel-rpc.QueryPayin 查询上游订单最新状态，
// 并复用统一状态机推进订单、补做账务入账与触发商户通知（用于掉回调补单与定时巡检）。
type SyncPayinOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSyncPayinOrderLogic 创建代收主动查单同步处理器。
func NewSyncPayinOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SyncPayinOrderLogic {
	return &SyncPayinOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SyncPayinOrder 主动向上游查单并驱动状态机流转。
func (l *SyncPayinOrderLogic) SyncPayinOrder(in *pb.SyncPayinOrderReq) (*pb.SyncPayinOrderResp, error) {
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
	if statemachine.IsOrderTerminal(int32(order.Status)) &&
		!(int32(order.Status) == statemachine.OrderStatusSuccess && int32(order.LedgerStatus) == statemachine.LedgerStatusUncredited) {
		return &pb.SyncPayinOrderResp{Transitioned: false, Order: orderToPB(order)}, nil
	}

	triggerType := in.TriggerType
	if triggerType <= 0 {
		triggerType = 3 // 默认归类运营人工同步
	}
	qResp, err := l.svcCtx.ChannelRpc.QueryPayin(l.ctx, &chpb.QueryPayinReq{
		TraceId:        strings.TrimSpace(in.TraceId),
		OrderNo:        order.OrderNo,
		ChannelOrderNo: order.ChannelOrderNo,
		ChannelCode:    order.ChannelCode,
		AccountCode:    order.AccountCode,
		TriggerType:    triggerType,
		OperatorId:     in.OperatorId,
		Currency:       order.Currency,
	})
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "channel QueryPayin failed: %v", err)
	}

	evType := statemachine.EventManualSync
	opType := int32(3) // 运营人员
	if triggerType == 1 {
		evType = statemachine.EventCronSync
		opType = 1 // 系统定时任务
	}
	transitioned, _, err := applyPayinTransition(l.ctx, l.svcCtx, order, transitionInput{
		TraceID:        strings.TrimSpace(in.TraceId),
		EventType:      evType,
		OperatorType:   opType,
		OperatorID:     in.OperatorId,
		ChannelOrderNo: qResp.ChannelOrderNo,
		StandardStatus: qResp.StandardStatus,
		PaidAmount:     qResp.PaidAmount,
		ChannelLogID:   qResp.ChannelLogId,
		StdErrorCode:   qResp.StdCode,
		RawErrorCode:   qResp.RawCode,
		FailReason:     qResp.RawMessage,
	})
	if err != nil {
		return nil, err
	}
	if qResp.CardMeta != nil {
		upsertPayinCardExt(l.ctx, l.svcCtx, order, cardExtPatch{Meta: qResp.CardMeta})
	}
	return &pb.SyncPayinOrderResp{
		Transitioned: transitioned,
		Order:        orderToPB(order),
	}, nil
}
