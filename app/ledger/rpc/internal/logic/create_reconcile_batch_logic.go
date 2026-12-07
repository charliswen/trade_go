package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/money"
)

// CreateReconcileBatchLogic 创建日终三方对账批次并原子写入对账差错明细。
type CreateReconcileBatchLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreateReconcileBatchLogic 创建三方对账批次写入处理器。
func NewCreateReconcileBatchLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateReconcileBatchLogic {
	return &CreateReconcileBatchLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateReconcileBatch 校验对账汇总金额与差异项后，事务落盘对账批次及差错单明细。
func (l *CreateReconcileBatchLogic) CreateReconcileBatch(in *pb.CreateReconcileBatchReq) (*pb.CreateReconcileBatchResp, error) {
	channelCode := strings.TrimSpace(in.ChannelCode)
	if channelCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code is required")
	}
	reconcileDate, err := parseRequiredDate(in.ReconcileDate, "reconcile_date")
	if err != nil {
		return nil, err
	}
	bizType := strings.ToUpper(strings.TrimSpace(in.BizType))
	switch bizType {
	case "PAYIN", "PAYOUT", "REFUND", "DISPUTE":
	default:
		return nil, status.Error(codes.InvalidArgument, "biz_type must be PAYIN, PAYOUT, REFUND, or DISPUTE")
	}
	ccy := strings.ToUpper(strings.TrimSpace(in.Currency))
	if len(ccy) < 2 || len(ccy) > 16 {
		return nil, status.Error(codes.InvalidArgument, "currency must be 2-16 chars")
	}

	localAmt, _, err := parseOptionalNonNegDecimal(in.LocalAmount, "local_amount", money.DBAmountScale)
	if err != nil {
		return nil, err
	}
	channelAmt, _, err := parseOptionalNonNegDecimal(in.ChannelAmount, "channel_amount", money.DBAmountScale)
	if err != nil {
		return nil, err
	}
	channelFee, _, err := parseOptionalNonNegDecimal(in.ChannelFeeAmount, "channel_fee_amount", money.DBAmountScale)
	if err != nil {
		return nil, err
	}

	diffCount := int64(len(in.Diffs))
	batchStatus := kernel.ReconcileBatchBalanced
	if diffCount > 0 {
		batchStatus = kernel.ReconcileBatchHasDiff
	}
	batchNo := l.svcCtx.IDGen.Next("RB")
	dateStr := reconcileDate.Format("2006-01-02")

	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		if _, err := session.ExecCtx(ctx,
			`INSERT INTO t_ledger_reconcile_batch (
			   batch_no, channel_code, reconcile_date, biz_type, currency,
			   local_count, local_amount, channel_count, channel_amount,
			   channel_fee_amount, diff_count, status, bill_file_key, error_msg
			 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '')`,
			batchNo, channelCode, dateStr, bizType, ccy,
			in.LocalCount, localAmt, in.ChannelCount, channelAmt,
			channelFee, diffCount, batchStatus, strings.TrimSpace(in.BillFileKey),
		); err != nil {
			if isMySQLDuplicateErr(err) {
				return status.Errorf(codes.AlreadyExists, "reconcile batch already exists for %s %s %s %s", channelCode, dateStr, bizType, ccy)
			}
			return err
		}

		for _, d := range in.Diffs {
			if d.DiffType < 1 || d.DiffType > 6 {
				return status.Errorf(codes.InvalidArgument, "diff_type %d must be in [1, 6]", d.DiffType)
			}
			dLocalAmt, _, err := parseOptionalNonNegDecimal(d.LocalAmount, "diff.local_amount", money.DBAmountScale)
			if err != nil {
				return err
			}
			dChannelAmt, _, err := parseOptionalNonNegDecimal(d.ChannelAmount, "diff.channel_amount", money.DBAmountScale)
			if err != nil {
				return err
			}
			diffNo := l.svcCtx.IDGen.Next("RD")
			if _, err := session.ExecCtx(ctx,
				`INSERT INTO t_ledger_reconcile_diff (
				   diff_no, batch_no, channel_code, reconcile_date, biz_type, currency,
				   order_no, channel_order_no, diff_type, local_amount, channel_amount,
				   local_status, channel_status, handle_status, adjust_no, handler_id, remark
				 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', 0, ?)`,
				diffNo, batchNo, channelCode, dateStr, bizType, ccy,
				strings.TrimSpace(d.OrderNo), strings.TrimSpace(d.ChannelOrderNo), d.DiffType,
				dLocalAmt, dChannelAmt,
				strings.TrimSpace(d.LocalStatus), strings.TrimSpace(d.ChannelStatus),
				kernel.ReconcileDiffPending, strings.TrimSpace(d.Remark),
			); err != nil {
				return err
			}
		}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	batch, err := l.svcCtx.ReconcileBatchModel.FindOneByBatchNo(l.ctx, batchNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload reconcile batch %s failed: %v", batchNo, err)
	}

	var diffRows []*model.TLedgerReconcileDiff
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &diffRows,
		`SELECT id, diff_no, batch_no, channel_code, reconcile_date, biz_type, currency,
		        order_no, channel_order_no, diff_type, local_amount, channel_amount,
		        local_status, channel_status, handle_status, adjust_no, handler_id,
		        handled_at, remark, created_at, updated_at
		   FROM t_ledger_reconcile_diff
		  WHERE batch_no = ?
		  ORDER BY id ASC`, batchNo,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "reload reconcile diffs for %s failed: %v", batchNo, err)
	}

	diffsPB := make([]*pb.ReconcileDiffInfo, 0, len(diffRows))
	for _, dr := range diffRows {
		diffsPB = append(diffsPB, reconcileDiffToPB(dr))
	}
	return &pb.CreateReconcileBatchResp{
		Batch: reconcileBatchToPB(batch),
		Diffs: diffsPB,
	}, nil
}
