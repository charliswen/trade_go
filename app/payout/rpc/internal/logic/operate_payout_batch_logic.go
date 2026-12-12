package logic

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/app/payout/statemachine"
)

// OperatePayoutBatchLogic 处理批量代付批次的运营操作：批量审核放行（approve）、驳回撤单（reject）与重算统计（refresh_stats）。
type OperatePayoutBatchLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewOperatePayoutBatchLogic 创建批量代付操作处理器。
func NewOperatePayoutBatchLogic(ctx context.Context, svcCtx *svc.ServiceContext) *OperatePayoutBatchLogic {
	return &OperatePayoutBatchLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// OperatePayoutBatch 执行批次审批放行、驳回或进度重算。
func (l *OperatePayoutBatchLogic) OperatePayoutBatch(in *pb.OperatePayoutBatchReq) (*pb.OperatePayoutBatchResp, error) {
	batchNo := strings.TrimSpace(in.BatchNo)
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if batchNo == "" || action == "" {
		return nil, status.Error(codes.InvalidArgument, "batch_no and action are required")
	}
	batch, err := l.svcCtx.BatchModel.FindOneByBatchNo(l.ctx, batchNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout batch not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout batch: %v", err)
	}

	switch action {
	case "refresh_stats":
		if updated := refreshPayoutBatchProgress(l.ctx, l.svcCtx, batchNo); updated != nil {
			batch = updated
		}
		return &pb.OperatePayoutBatchResp{Batch: batchToPB(batch)}, nil

	case "approve":
		if batch.Status == BatchStatusCompleted || batch.Status == BatchStatusRejected {
			return nil, status.Errorf(codes.FailedPrecondition, "batch %s is already terminal (status=%d)", batchNo, batch.Status)
		}
		// 放行该批次下所有处于待确认（PENDING_CONFIRM）的子单并推进上游派发
		var confirmNos []string
		_ = l.svcCtx.DB.QueryRowsCtx(l.ctx, &confirmNos,
			"SELECT c.`confirm_no` FROM `t_payout_confirm` c INNER JOIN `t_payout_order` o ON c.`order_no` = o.`order_no` WHERE o.`batch_no` = ? AND c.`status` = ?",
			batchNo, statemachine.ConfirmStatusPending,
		)
		approveLogic := NewApproveConfirmLogic(l.ctx, l.svcCtx)
		approverName := fmt.Sprintf("admin:%d", in.OperatorId)
		for _, cNo := range confirmNos {
			_, _ = approveLogic.ApproveConfirm(&pb.ApproveConfirmReq{
				TraceId:       strings.TrimSpace(in.TraceId),
				ConfirmNo:     cNo,
				Approved:      true,
				ConfirmedBy:   approverName,
				SourceChannel: 1, // 1: 运营后台
				OperatorId:    in.OperatorId,
			})
		}
		batch.Status = BatchStatusProcessing
		if r := strings.TrimSpace(in.Reason); r != "" {
			batch.Remark = truncateStr(r, 500)
		}
		_ = l.svcCtx.BatchModel.Update(l.ctx, batch)
		if updated := refreshPayoutBatchProgress(l.ctx, l.svcCtx, batchNo); updated != nil {
			batch = updated
		}
		return &pb.OperatePayoutBatchResp{Batch: batchToPB(batch)}, nil

	case "reject":
		if batch.Status == BatchStatusCompleted || batch.Status == BatchStatusRejected {
			return nil, status.Errorf(codes.FailedPrecondition, "batch %s is already terminal (status=%d)", batchNo, batch.Status)
		}
		reason := firstNonEmpty(strings.TrimSpace(in.Reason), "batch rejected by operator")
		// 取消该批次下全部尚处于待确认（1）或排队中（2）的子单并安全解冻资金
		var cancelOrderNos []string
		_ = l.svcCtx.DB.QueryRowsCtx(l.ctx, &cancelOrderNos,
			"SELECT `order_no` FROM `t_payout_order` WHERE `batch_no` = ? AND `status` IN (?, ?)",
			batchNo, statemachine.OrderStatusPendingConfirm, statemachine.OrderStatusQueued,
		)
		cancelLogic := NewCancelPayoutOrderLogic(l.ctx, l.svcCtx)
		for _, oNo := range cancelOrderNos {
			_, _ = cancelLogic.CancelPayoutOrder(&pb.CancelPayoutOrderReq{
				TraceId:    strings.TrimSpace(in.TraceId),
				OrderNo:    oNo,
				Reason:     reason,
				OperatorId: in.OperatorId,
			})
		}
		batch.Status = BatchStatusRejected
		batch.Remark = truncateStr(reason, 500)
		_ = l.svcCtx.BatchModel.Update(l.ctx, batch)
		if updated := refreshPayoutBatchProgress(l.ctx, l.svcCtx, batchNo); updated != nil {
			batch = updated
		}
		return &pb.OperatePayoutBatchResp{Batch: batchToPB(batch)}, nil

	default:
		return nil, status.Errorf(codes.InvalidArgument, "unsupported batch action %q (allowed: approve, reject, refresh_stats)", action)
	}
}
