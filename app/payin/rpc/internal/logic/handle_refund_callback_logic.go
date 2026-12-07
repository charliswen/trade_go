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
)

// HandleRefundCallbackLogic 接收经 webhook 与 channel-rpc 验签后的上游退款异步通知，
// 强幂等完成原单已退金额累加、账务扣款与商户 REFUND_SUCCESS 回调投递。
type HandleRefundCallbackLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewHandleRefundCallbackLogic 创建上游退款回调处理器。
func NewHandleRefundCallbackLogic(ctx context.Context, svcCtx *svc.ServiceContext) *HandleRefundCallbackLogic {
	return &HandleRefundCallbackLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// HandleRefundCallback 根据 refund_no 或 channel_refund_no 定位退款单并推进退款终态。
func (l *HandleRefundCallbackLogic) HandleRefundCallback(in *pb.HandleRefundCallbackReq) (*pb.HandleRefundCallbackResp, error) {
	refundNo := strings.TrimSpace(in.RefundNo)
	chRefNo := strings.TrimSpace(in.ChannelRefundNo)
	if refundNo == "" && chRefNo == "" {
		return nil, status.Error(codes.InvalidArgument, "refund_no or channel_refund_no is required")
	}

	var (
		ref *model.TPayinRefund
		err error
	)
	if refundNo != "" {
		ref, err = l.svcCtx.RefundModel.FindOneByRefundNo(l.ctx, refundNo)
	}
	if (ref == nil || errors.Is(err, model.ErrNotFound)) && chRefNo != "" {
		var resolved string
		qErr := l.svcCtx.DB.QueryRowCtx(l.ctx, &resolved,
			"SELECT `refund_no` FROM `t_payin_refund` WHERE `channel_refund_no` = ? ORDER BY `id` DESC LIMIT 1", chRefNo)
		if qErr == nil && resolved != "" {
			ref, err = l.svcCtx.RefundModel.FindOneByRefundNo(l.ctx, resolved)
		}
	}
	if err != nil || ref == nil {
		if errors.Is(err, model.ErrNotFound) || ref == nil {
			return nil, status.Errorf(codes.NotFound, "payin refund not found (refund_no=%s channel_refund_no=%s)", refundNo, chRefNo)
		}
		return nil, status.Errorf(codes.Internal, "query payin refund: %v", err)
	}

	order, err := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, ref.OrderNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load original order for refund callback: %v", err)
	}

	transitioned, err := finalizeRefundOutcome(l.ctx, l.svcCtx, ref, order, in.StandardStatus, chRefNo, in.FailReason, strings.TrimSpace(in.TraceId), 0)
	if err != nil {
		return nil, err
	}
	return &pb.HandleRefundCallbackResp{
		Transitioned:    transitioned,
		CurrentStatus:   int32(ref.Status),
		DeductStatus:    int32(ref.DeductStatus),
		LedgerJournalNo: ref.LedgerJournalNo,
	}, nil
}
