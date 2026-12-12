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

// SyncPayinRefundLogic 主动调用 channel-rpc.QueryRefund 核实上游退款终态，并复用 finalizeRefundOutcome 完成账务扣款与预拒付联动。
type SyncPayinRefundLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSyncPayinRefundLogic 创建代收退款主动查单处理器。
func NewSyncPayinRefundLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SyncPayinRefundLogic {
	return &SyncPayinRefundLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SyncPayinRefund 核实处理中（PENDING/REFUNDING）或待补扣退款单的上游状态并推进终态。
func (l *SyncPayinRefundLogic) SyncPayinRefund(in *pb.SyncPayinRefundReq) (*pb.SyncPayinRefundResp, error) {
	refundNo := strings.TrimSpace(in.RefundNo)
	if refundNo == "" {
		return nil, status.Error(codes.InvalidArgument, "refund_no is required")
	}

	ref, err := l.svcCtx.RefundModel.FindOneByRefundNo(l.ctx, refundNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payin refund not found")
		}
		return nil, status.Errorf(codes.Internal, "query payin refund: %v", err)
	}
	// 已失败终态或已成功且已完成扣款/转待补扣的退款单直接幂等返回
	if int32(ref.Status) == statemachine.RefundStatusFailed ||
		(int32(ref.Status) == statemachine.RefundStatusSuccess &&
			(int32(ref.DeductStatus) == statemachine.DeductStatusDeducted || int32(ref.DeductStatus) == statemachine.DeductStatusPendingMakeup)) {
		return &pb.SyncPayinRefundResp{Transitioned: false, Refund: refundToPB(ref)}, nil
	}

	order, err := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, ref.OrderNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load original payin order for refund sync: %v", err)
	}

	if l.svcCtx.ChannelRpc == nil {
		return nil, status.Error(codes.Unavailable, "channel rpc unavailable")
	}
	qResp, qErr := l.svcCtx.ChannelRpc.QueryRefund(l.ctx, &chpb.QueryRefundReq{
		TraceId:         strings.TrimSpace(in.TraceId),
		RefundNo:        ref.RefundNo,
		ChannelRefundNo: ref.ChannelRefundNo,
		OrderNo:         order.OrderNo,
		ChannelOrderNo:  order.ChannelOrderNo,
		ChannelCode:     order.ChannelCode,
		AccountCode:     order.AccountCode,
		Currency:        order.Currency,
	})
	if qErr != nil {
		return nil, status.Errorf(codes.Unavailable, "channel QueryRefund failed: %v", qErr)
	}

	transitioned, err := finalizeRefundOutcome(
		l.ctx, l.svcCtx, ref, order,
		qResp.StandardStatus, qResp.ChannelRefundNo,
		firstNonEmpty(qResp.RawMessage, qResp.RawCode),
		strings.TrimSpace(in.TraceId), int64(in.OperatorId),
	)
	if err != nil {
		return nil, err
	}
	return &pb.SyncPayinRefundResp{Transitioned: transitioned, Refund: refundToPB(ref)}, nil
}
