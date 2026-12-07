package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/app/payout/statemachine"
)

// ApproveConfirmLogic 处理大额/突发代付的运营二次确认审批（通过则推进排队并派发上游；拒绝则解冻退回商户资金）。
type ApproveConfirmLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewApproveConfirmLogic 创建代付二次确认审批处理器。
func NewApproveConfirmLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ApproveConfirmLogic {
	return &ApproveConfirmLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ApproveConfirm 原子审批 t_payout_confirm 并驱动对应代付订单出款或解冻取消。
func (l *ApproveConfirmLogic) ApproveConfirm(in *pb.ApproveConfirmReq) (*pb.ApproveConfirmResp, error) {
	confirmNo := strings.TrimSpace(in.ConfirmNo)
	orderNo := strings.TrimSpace(in.OrderNo)
	if confirmNo == "" && orderNo == "" {
		return nil, status.Error(codes.InvalidArgument, "confirm_no or order_no is required")
	}

	var (
		cf  *model.TPayoutConfirm
		err error
	)
	if confirmNo != "" {
		cf, err = l.svcCtx.ConfirmModel.FindOneByConfirmNo(l.ctx, confirmNo)
	} else {
		cf, err = l.svcCtx.ConfirmModel.FindOneByOrderNo(l.ctx, orderNo)
	}
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout confirm record not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout confirm: %v", err)
	}

	order, err := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, cf.OrderNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "query payout order for confirm: %v", err)
	}

	// 已审批过则幂等返回当前状态
	if int32(cf.Status) != statemachine.ConfirmStatusPending {
		return &pb.ApproveConfirmResp{
			ConfirmStatus: int32(cf.Status),
			OrderStatus:   int32(order.Status),
		}, nil
	}

	now := time.Now().UTC()
	srcCh := int64(in.SourceChannel)
	if srcCh <= 0 {
		srcCh = 1
	}
	cf.ConfirmChannel = srcCh
	cf.ConfirmedBy = strings.TrimSpace(in.ConfirmedBy)
	cf.ConfirmedAt = sql.NullTime{Time: now, Valid: true}

	if in.Approved {
		cf.Status = int64(statemachine.ConfirmStatusApproved)
		if err := l.svcCtx.ConfirmModel.Update(l.ctx, cf); err != nil {
			return nil, status.Errorf(codes.Internal, "approve confirm record: %v", err)
		}
		updated := *order
		updated.Status = int64(statemachine.OrderStatusQueued)
		ok, err := l.svcCtx.OrderModel.UpdateStatusCAS(l.ctx, &updated, int64(statemachine.OrderStatusPendingConfirm))
		if err != nil {
			return nil, status.Errorf(codes.Internal, "transition order to queued: %v", err)
		}
		if ok {
			*order = updated
			appendOrderLog(l.ctx, l.svcCtx, &model.TPayoutOrderLog{
				OrderNo:      order.OrderNo,
				MerchantId:   order.MerchantId,
				EventType:    int64(statemachine.EventConfirmReview),
				FromStatus:   int64(statemachine.OrderStatusPendingConfirm),
				ToStatus:     int64(statemachine.OrderStatusQueued),
				ChannelCode:  order.ChannelCode,
				OperatorType: 3,
				OperatorId:   int64(in.OperatorId),
				TraceId:      strings.TrimSpace(in.TraceId),
				ResultCode:   "APPROVED",
				Remark:       firstNonEmpty(strings.TrimSpace(in.Remark), "confirm approved by "+cf.ConfirmedBy),
			})
			if err := dispatchPayoutToChannel(l.ctx, l.svcCtx, order, nil, strings.TrimSpace(in.TraceId), 0); err != nil {
				return nil, err
			}
		}
		return &pb.ApproveConfirmResp{
			ConfirmStatus: int32(cf.Status),
			OrderStatus:   int32(order.Status),
		}, nil
	}

	// 拒绝审批：更新确认单为 REJECTED，推进订单至 CANCELED(7) 并解冻商户冻结金额
	cf.Status = int64(statemachine.ConfirmStatusRejected)
	cf.RejectReason = truncateStr(firstNonEmpty(strings.TrimSpace(in.Remark), "confirm rejected"), 500)
	if err := l.svcCtx.ConfirmModel.Update(l.ctx, cf); err != nil {
		return nil, status.Errorf(codes.Internal, "reject confirm record: %v", err)
	}
	_, curStatus, err := applyPayoutTransition(l.ctx, l.svcCtx, order, payoutTransitionInput{
		TraceID:        strings.TrimSpace(in.TraceId),
		EventType:      statemachine.EventConfirmReview,
		OperatorType:   3,
		OperatorID:     in.OperatorId,
		StandardStatus: "CANCELED",
		StdErrorCode:   "CONFIRM_REJECTED",
		FailReason:     cf.RejectReason,
	})
	if err != nil {
		return nil, err
	}
	return &pb.ApproveConfirmResp{
		ConfirmStatus: int32(cf.Status),
		OrderStatus:   curStatus,
	}, nil
}
