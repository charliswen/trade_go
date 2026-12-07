package logic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/app/payout/statemachine"
	"trade_go/pkg/money"
)

// ProcessPartialRefundLogic 处理代付部分成功（PARTIAL_SUCCESS）未出款差额的运营人工核实退回：
// 通过 ledger-rpc.SettlePayout(Outcome=PARTIAL_SUCCESS, SubSeq=2, UnfreezeAmount=refundAmt) 将冻结池中剩余未出款金额退还至商户可用余额，
// 并以 CAS 严格校验 pending_refund_amount >= refundAmt 防止并发超退。
type ProcessPartialRefundLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewProcessPartialRefundLogic 创建代付部分成功人工退回处理器。
func NewProcessPartialRefundLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ProcessPartialRefundLogic {
	return &ProcessPartialRefundLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ProcessPartialRefund 执行二段式解冻退还商户余额并更新 t_payout_partial_refund 与 t_payout_order。
func (l *ProcessPartialRefundLogic) ProcessPartialRefund(in *pb.ProcessPartialRefundReq) (*pb.ProcessPartialRefundResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	refundNo := strings.TrimSpace(in.RefundNo)
	if orderNo == "" && refundNo == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no or refund_no is required")
	}

	var pr *model.TPayoutPartialRefund
	if refundNo != "" {
		row, err := l.svcCtx.PartialRefundModel.FindOneByRefundNo(l.ctx, refundNo)
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				return nil, status.Error(codes.NotFound, "partial refund task not found")
			}
			return nil, status.Errorf(codes.Internal, "query partial refund task: %v", err)
		}
		pr = row
		orderNo = pr.OrderNo
	} else {
		row, err := l.svcCtx.PartialRefundModel.FindOneByIdempotentKey(l.ctx, "PARTIAL_REFUND:"+orderNo)
		if err == nil && row != nil {
			pr = row
		}
	}

	order, err := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, orderNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout order not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout order: %v", err)
	}
	if int32(order.Status) != statemachine.OrderStatusPartialSuccess {
		return nil, status.Errorf(codes.FailedPrecondition, "payout order %s is not PARTIAL_SUCCESS (status=%d)", orderNo, order.Status)
	}

	// 若该退回任务已完成则幂等返回
	if pr != nil && int32(pr.Status) == statemachine.PartialRefundStatusRefunded {
		return &pb.ProcessPartialRefundResp{
			RefundNo:        pr.RefundNo,
			Status:          int32(pr.Status),
			RefundedAmount:  pr.RefundAmount.String(),
			LedgerJournalNo: pr.LedgerJournalNo,
		}, nil
	}

	refundAmt := order.PendingRefundAmount
	if strings.TrimSpace(in.RefundAmount) != "" {
		parsed, err := money.Parse(in.RefundAmount)
		if err != nil || !parsed.IsPositive() {
			return nil, status.Error(codes.InvalidArgument, "refund_amount must be positive")
		}
		refundAmt = money.RoundAmount(parsed)
	}
	if !refundAmt.IsPositive() || refundAmt.GreaterThan(order.PendingRefundAmount) {
		return nil, status.Errorf(codes.FailedPrecondition, "refund_amount %s exceeds pending_refund_amount %s", refundAmt.String(), order.PendingRefundAmount.String())
	}

	// 若尚未存在工单则幂等创建
	if pr == nil {
		pr = &model.TPayoutPartialRefund{
			RefundNo:                   l.svcCtx.IDGen.Next("PR"),
			IdempotentKey:              "PARTIAL_REFUND:" + order.OrderNo,
			OrderNo:                    order.OrderNo,
			MerchantId:                 order.MerchantId,
			MerchantNo:                 order.MerchantNo,
			MerchantOrderNo:            order.MerchantOrderNo,
			ChannelCode:                order.ChannelCode,
			Currency:                   order.Currency,
			ApplyAmount:                order.ApplyAmount,
			SuccessAmount:              order.SuccessAmount,
			FailedAmount:               order.FailedAmount,
			RefundAmount:               refundAmt,
			HandleMode:                 int64(statemachine.PartialRefundModeManual),
			ChannelAutoRefundSupported: 0,
			UpstreamRefundStatus:       2, // 2: 上游已确认退回
			Status:                     int64(statemachine.PartialRefundStatusProcessing),
			OperatorType:               2,
			OperatorId:                 int64(in.OperatorId),
		}
		res, err := l.svcCtx.PartialRefundModel.Insert(l.ctx, pr)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert partial refund task: %v", err)
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			pr.Id = id
		}
	}

	// 调用 ledger-rpc.SettlePayout(SubSeq=2) 强幂等解冻退还剩余金额至商户可用池
	sResp, err := l.svcCtx.LedgerRpc.SettlePayout(l.ctx, &ledgerpb.SettlePayoutReq{
		IdempotencyKey: "PAYOUT_PARTIAL_2:" + order.OrderNo,
		OrderNo:        order.OrderNo,
		MerchantId:     uint64(order.MerchantId),
		Currency:       order.Currency,
		Outcome:        "PARTIAL_SUCCESS",
		DeductAmount:   "0",
		UnfreezeAmount: refundAmt.String(),
		MerchantFee:    "0",
		SubSeq:         2, // 第二段：人工退回剩余未出款冻结资金
		TraceId:        strings.TrimSpace(in.TraceId),
	})
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "ledger partial refund unfreeze failed: %v", err)
	}

	finalOrderRefStatus := int64(statemachine.PartialRefundStatusPending)
	if refundAmt.Equal(order.PendingRefundAmount) {
		finalOrderRefStatus = int64(statemachine.PartialRefundStatusRefunded)
	}
	ok, err := l.svcCtx.OrderModel.RecordPartialRefundCAS(l.ctx, order, refundAmt, finalOrderRefStatus)
	if err != nil || !ok {
		return nil, status.Errorf(codes.FailedPrecondition, "concurrent partial refund conflict: err=%v", err)
	}

	now := time.Now().UTC()
	pr.RefundAmount = refundAmt
	pr.UpstreamRefundStatus = 2
	pr.UpstreamVerifyNote = truncateStr(strings.TrimSpace(in.UpstreamVerifyNote), 500)
	pr.Status = int64(statemachine.PartialRefundStatusRefunded)
	pr.LedgerJournalNo = sResp.JournalNo
	pr.OperatorType = 2
	pr.OperatorId = int64(in.OperatorId)
	pr.ReviewerId = int64(in.OperatorId)
	pr.ReviewedAt = sql.NullTime{Time: now, Valid: true}
	pr.CompletedAt = sql.NullTime{Time: now, Valid: true}
	pr.Remark = truncateStr(strings.TrimSpace(in.Remark), 500)
	_ = l.svcCtx.PartialRefundModel.Update(l.ctx, pr)

	appendOrderLog(l.ctx, l.svcCtx, &model.TPayoutOrderLog{
		OrderNo:      order.OrderNo,
		MerchantId:   order.MerchantId,
		EventType:    int64(statemachine.EventPartialRefund),
		FromStatus:   order.Status,
		ToStatus:     order.Status,
		ChannelCode:  order.ChannelCode,
		OperatorType: 3,
		OperatorId:   int64(in.OperatorId),
		TraceId:      strings.TrimSpace(in.TraceId),
		ResultCode:   "PARTIAL_REFUNDED",
		Remark:       fmt.Sprintf("manual partial refund %s -> journal=%s", refundAmt.String(), sResp.JournalNo),
	})
	writePayoutOutbox(l.ctx, l.svcCtx, "trade.payout.partial_refunded", pr.RefundNo, map[string]any{
		"refund_no":      pr.RefundNo,
		"order_no":       order.OrderNo,
		"merchant_id":    order.MerchantId,
		"currency":       order.Currency,
		"refund_amount":  refundAmt.String(),
		"ledger_journal": sResp.JournalNo,
	})

	return &pb.ProcessPartialRefundResp{
		RefundNo:        pr.RefundNo,
		Status:          int32(pr.Status),
		RefundedAmount:  refundAmt.String(),
		LedgerJournalNo: sResp.JournalNo,
	}, nil
}
