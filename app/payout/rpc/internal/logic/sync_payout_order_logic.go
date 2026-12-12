package logic

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	chpb "trade_go/app/channel/rpc/pb"
	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/app/payout/statemachine"
)

// SyncPayoutOrderLogic 主动调用 channel-rpc.QueryPayout 核实上游代付状态并复用统一状态机推进与结算。
type SyncPayoutOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSyncPayoutOrderLogic 创建代付主动查单同步处理器。
func NewSyncPayoutOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SyncPayoutOrderLogic {
	return &SyncPayoutOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SyncPayoutOrder 主动查单推进 PROCESSING/UNCLAIMED 订单，或对未完成结算的终态订单执行幂等补偿。
func (l *SyncPayoutOrderLogic) SyncPayoutOrder(in *pb.SyncPayoutOrderReq) (*pb.SyncPayoutOrderResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	if orderNo == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no is required")
	}
	order, err := l.svcCtx.OrderModel.FindOneByOrderNoFresh(l.ctx, orderNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout order not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout order: %v", err)
	}
	if statemachine.IsOrderTerminal(int32(order.Status)) && order.LedgerJournalNo != "" {
		return &pb.SyncPayoutOrderResp{Transitioned: false, Order: orderToPB(order)}, nil
	}

	if order.Status == int64(statemachine.OrderStatusFreezePending) || order.Status == int64(statemachine.OrderStatusPendingConfirm) {
		return &pb.SyncPayoutOrderResp{Order: orderToPB(order)}, nil
	}
	if order.Status == int64(statemachine.OrderStatusQueued) {
		var ready bool
		if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &ready, "SELECT dispatch_ready FROM t_payout_order WHERE id=?", order.Id); err != nil {
			return nil, status.Errorf(codes.Unavailable, "check payout dispatch state: %v", err)
		}
		if ready {
			return &pb.SyncPayoutOrderResp{Order: orderToPB(order)}, nil
		}
	}

	// 无上游单号且刚提交派发时先等待提交 RPC 收尾，避免把通道尚未建单当成终态。
	if order.Status == int64(statemachine.OrderStatusProcessing) && order.ChannelOrderNo == "" &&
		time.Since(order.UpdatedAt) < payoutSubmissionRecoveryDelay {
		return &pb.SyncPayoutOrderResp{Order: orderToPB(order)}, nil
	}

	triggerType := in.TriggerType
	if triggerType <= 0 {
		triggerType = 3
	}
	qResp, err := l.svcCtx.ChannelRpc.QueryPayout(l.ctx, &chpb.QueryPayoutReq{
		TraceId:        strings.TrimSpace(in.TraceId),
		OrderNo:        order.OrderNo,
		ChannelOrderNo: order.ChannelOrderNo,
		ChannelCode:    order.ChannelCode,
		AccountCode:    order.AccountCode,
		TriggerType:    triggerType,
		OperatorId:     in.OperatorId,
		Currency:       order.Currency,
		ClaimToken:     order.DrawToken,
	})
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "channel QueryPayout failed: %v", err)
	}
	if qResp == nil {
		return nil, status.Error(codes.Unavailable, "channel QueryPayout returned no result")
	}

	evType := statemachine.EventManualSync
	opType := int32(3)
	if triggerType == 1 {
		evType = statemachine.EventCronSync
		opType = 1
	}
	targetStd := qResp.StandardStatus
	upperStd := strings.ToUpper(strings.TrimSpace(targetStd))
	if upperStd == "FINAL_FAIL" && !qResp.IsFinalFail {
		targetStd = "UNKNOWN"
	}
	if qResp.Unclaimed && (upperStd == "PENDING" || upperStd == "PROCESSING") {
		targetStd = "UNCLAIMED"
	}
	transitioned, _, err := applyPayoutTransition(l.ctx, l.svcCtx, order, payoutTransitionInput{
		TraceID:        strings.TrimSpace(in.TraceId),
		EventType:      evType,
		OperatorType:   opType,
		OperatorID:     in.OperatorId,
		ChannelOrderNo: qResp.ChannelOrderNo,
		StandardStatus: targetStd,
		SuccessAmount:  qResp.SuccessAmount,
		ChannelLogID:   qResp.ChannelLogId,
		IsUnclaimed:    qResp.Unclaimed,
		DrawToken:      qResp.ClaimToken,
		DrawURL:        qResp.ClaimUrl,
		StdErrorCode:   qResp.StdCode,
		RawErrorCode:   qResp.RawCode,
		FailReason:     qResp.RawMessage,
	})
	if err != nil {
		return nil, err
	}
	return &pb.SyncPayoutOrderResp{Transitioned: transitioned, Order: orderToPB(order)}, nil
}
