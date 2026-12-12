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

// HandleChannelCallbackLogic 接收经 webhook 边缘与 channel-rpc 验签标准化后的上游代付异步通知，
// 强幂等推进订单状态、完成 ledger 实扣/解冻/部分成功二段结算，并投递商户异步回调。
type HandleChannelCallbackLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewHandleChannelCallbackLogic 创建上游代付回调处理器。
func NewHandleChannelCallbackLogic(ctx context.Context, svcCtx *svc.ServiceContext) *HandleChannelCallbackLogic {
	return &HandleChannelCallbackLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// HandleChannelCallback 根据 order_no（或兜底 channel_order_no / draw_token）定位代付订单并驱动原子状态机流转。
func (l *HandleChannelCallbackLogic) HandleChannelCallback(in *pb.HandleChannelCallbackReq) (*pb.HandleChannelCallbackResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	chOrderNo := strings.TrimSpace(in.ChannelOrderNo)
	claimToken := strings.TrimSpace(in.ClaimToken)
	if orderNo == "" && chOrderNo == "" && claimToken == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no, channel_order_no or claim_token is required")
	}

	var (
		order *model.TPayoutOrder
		err   error
	)
	if orderNo != "" {
		order, err = l.svcCtx.OrderModel.FindOneByOrderNoFresh(l.ctx, orderNo)
	}
	if (order == nil || errors.Is(err, model.ErrNotFound)) && chOrderNo != "" {
		var resolvedOrderNo string
		qErr := l.svcCtx.DB.QueryRowCtx(l.ctx, &resolvedOrderNo,
			"SELECT `order_no` FROM `t_payout_order` WHERE `channel_order_no` = ? ORDER BY `id` DESC LIMIT 1", chOrderNo)
		if qErr == nil && resolvedOrderNo != "" {
			order, err = l.svcCtx.OrderModel.FindOneByOrderNoFresh(l.ctx, resolvedOrderNo)
		}
	}
	if (order == nil || errors.Is(err, model.ErrNotFound)) && claimToken != "" {
		var resolvedOrderNo string
		qErr := l.svcCtx.DB.QueryRowCtx(l.ctx, &resolvedOrderNo,
			"SELECT `order_no` FROM `t_payout_order` WHERE `draw_token` = ? ORDER BY `id` DESC LIMIT 1", claimToken)
		if qErr == nil && resolvedOrderNo != "" {
			order, err = l.svcCtx.OrderModel.FindOneByOrderNoFresh(l.ctx, resolvedOrderNo)
		}
	}
	if err != nil || order == nil {
		if errors.Is(err, model.ErrNotFound) || order == nil {
			return nil, status.Errorf(codes.NotFound, "payout order not found (order_no=%s channel_order_no=%s claim_token=%s)", orderNo, chOrderNo, claimToken)
		}
		return nil, status.Errorf(codes.Internal, "query payout order for callback: %v", err)
	}

	targetStd := in.StandardStatus
	upperStd := strings.ToUpper(strings.TrimSpace(targetStd))
	if in.Unclaimed && (upperStd == "PENDING" || upperStd == "PROCESSING") {
		targetStd = "UNCLAIMED"
	}
	transitioned, curStatus, err := applyPayoutTransition(l.ctx, l.svcCtx, order, payoutTransitionInput{
		TraceID:        strings.TrimSpace(in.TraceId),
		EventType:      statemachine.EventUpstreamNotify,
		OperatorType:   2, // 2: 上游回调
		ChannelOrderNo: chOrderNo,
		StandardStatus: targetStd,
		SuccessAmount:  in.SuccessAmount,
		ChannelLogID:   in.ChannelLogId,
		IsUnclaimed:    in.Unclaimed,
		IsConfirm:      in.IsConfirm,
		DrawToken:      claimToken,
		DrawURL:        strings.TrimSpace(in.ClaimUrl),
		StdErrorCode:   in.StdErrorCode,
		RawErrorCode:   in.RawErrorCode,
		FailReason:     in.FailReason,
	})
	if err != nil {
		return nil, err
	}
	return &pb.HandleChannelCallbackResp{
		Transitioned:  transitioned,
		CurrentStatus: curStatus,
	}, nil
}
