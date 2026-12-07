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

// HandleChannelCallbackLogic 接收经 webhook 边缘与 channel-rpc 验签标准化后的上游代收异步通知，
// 强幂等推进订单状态机、驱动 ledger 入账并异步通知商户。
type HandleChannelCallbackLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewHandleChannelCallbackLogic 创建上游代收回调处理器。
func NewHandleChannelCallbackLogic(ctx context.Context, svcCtx *svc.ServiceContext) *HandleChannelCallbackLogic {
	return &HandleChannelCallbackLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// HandleChannelCallback 根据 order_no（或兜底 channel_order_no）查找订单并驱动原子状态机流转。
func (l *HandleChannelCallbackLogic) HandleChannelCallback(in *pb.HandleChannelCallbackReq) (*pb.HandleChannelCallbackResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	chOrderNo := strings.TrimSpace(in.ChannelOrderNo)
	if orderNo == "" && chOrderNo == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no or channel_order_no is required")
	}

	var (
		order *model.TPayinOrder
		err   error
	)
	if orderNo != "" {
		order, err = l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, orderNo)
	}
	if (order == nil || errors.Is(err, model.ErrNotFound)) && chOrderNo != "" {
		// 若上游回调仅携带通道单号，通过 idx_channel_order 反查平台单号
		var resolvedOrderNo string
		qErr := l.svcCtx.DB.QueryRowCtx(l.ctx, &resolvedOrderNo,
			"SELECT `order_no` FROM `t_payin_order` WHERE `channel_order_no` = ? ORDER BY `id` DESC LIMIT 1", chOrderNo)
		if qErr == nil && resolvedOrderNo != "" {
			order, err = l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, resolvedOrderNo)
		}
	}
	if err != nil || order == nil {
		if errors.Is(err, model.ErrNotFound) || order == nil {
			return nil, status.Errorf(codes.NotFound, "payin order not found (order_no=%s channel_order_no=%s)", orderNo, chOrderNo)
		}
		return nil, status.Errorf(codes.Internal, "query payin order for callback: %v", err)
	}

	transitioned, curStatus, err := applyPayinTransition(l.ctx, l.svcCtx, order, transitionInput{
		TraceID:        strings.TrimSpace(in.TraceId),
		EventType:      statemachine.EventUpstreamNotify,
		OperatorType:   2, // 2: 上游回调
		ChannelOrderNo: chOrderNo,
		StandardStatus: in.StandardStatus,
		PaidAmount:     in.PaidAmount,
		ChannelLogID:   in.ChannelLogId,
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
