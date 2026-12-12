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

// ProcessPartialRefundLogic 处理代付部分成功（PARTIAL_SUCCESS）未出款差额的双人复核（Maker-Checker）人工退回：
//   - 阶段 1（action=submit / 工单处于 PENDING=1）：运营初审核实上游退汇凭证（upstream_verify_note 必填），锁定本次退回金额并置工单为 PROCESSING(2) 待复核；
//   - 阶段 2（action=approve / 工单处于 PROCESSING=2）：独立复核人（严格校验 reviewer_id != operator_id）审批放行，
//     按已完成退回数动态递增 SubSeq（2, 3, ...）及按工单唯一幂等键（PAYOUT_PARTIAL_REFUND:<refund_no>）调用 ledger-rpc.SettlePayout 解冻退还商户余额；
//     若本次仅为分次退回（退后仍有剩余 pending_refund_amount > 0），自动生成下一笔待处理退回工单供后续核实退回；
//   - 阶段 2 驳回（action=reject）：独立复核人将工单退回 PENDING(1) 并清空初审提交人以便重新核实。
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

// ProcessPartialRefund 执行双人复核部分退回流程（初审提交 -> 复核放行/驳回 -> 账务解冻与分次续单）。
func (l *ProcessPartialRefundLogic) ProcessPartialRefund(in *pb.ProcessPartialRefundReq) (*pb.ProcessPartialRefundResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	refundNo := strings.TrimSpace(in.RefundNo)
	if orderNo == "" && refundNo == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no or refund_no is required")
	}
	if in.OperatorId == 0 {
		return nil, status.Error(codes.InvalidArgument, "operator_id is required for partial refund review")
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
		row, err := l.svcCtx.PartialRefundModel.FindLatestOpenByOrderNo(l.ctx, orderNo)
		if err == nil && row != nil {
			pr = row
		} else if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "query open partial refund task: %v", err)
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

	// 若指定工单已完成退回则幂等返回
	if pr != nil && int32(pr.Status) == statemachine.PartialRefundStatusRefunded {
		return &pb.ProcessPartialRefundResp{
			RefundNo:        pr.RefundNo,
			Status:          int32(pr.Status),
			RefundedAmount:  pr.RefundAmount.String(),
			LedgerJournalNo: pr.LedgerJournalNo,
		}, nil
	}

	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action == "" {
		if pr != nil && int32(pr.Status) == statemachine.PartialRefundStatusProcessing {
			action = "approve"
		} else {
			action = "submit"
		}
	}

	switch action {
	case "submit":
		return l.handleSubmit(in, order, pr)
	case "approve":
		return l.handleApprove(in, order, pr)
	case "reject":
		return l.handleReject(in, order, pr)
	default:
		return nil, status.Errorf(codes.InvalidArgument, "unsupported partial refund action %q (expected submit/approve/reject)", in.Action)
	}
}

// handleSubmit 阶段 1（Maker）：校验上游回单核实凭证必填与退回金额合法性，将工单锁定为 PROCESSING(2) 等待第二人复核。
func (l *ProcessPartialRefundLogic) handleSubmit(
	in *pb.ProcessPartialRefundReq,
	order *model.TPayoutOrder,
	pr *model.TPayoutPartialRefund,
) (*pb.ProcessPartialRefundResp, error) {
	verifyNote := strings.TrimSpace(in.UpstreamVerifyNote)
	if len(verifyNote) < 4 {
		return nil, status.Error(codes.InvalidArgument, "upstream_verify_note is required (at least 4 characters, e.g. bank/PSP return receipt no)")
	}
	if !order.PendingRefundAmount.IsPositive() {
		return nil, status.Error(codes.FailedPrecondition, "no pending refund amount remaining on this payout order")
	}

	refundAmt := order.PendingRefundAmount
	if strings.TrimSpace(in.RefundAmount) != "" {
		parsed, err := money.Parse(in.RefundAmount)
		if err != nil || !parsed.IsPositive() {
			return nil, status.Error(codes.InvalidArgument, "refund_amount must be positive")
		}
		refundAmt = money.RoundAmount(parsed)
	}
	if refundAmt.GreaterThan(order.PendingRefundAmount) {
		return nil, status.Errorf(codes.FailedPrecondition, "refund_amount %s exceeds pending_refund_amount %s", refundAmt.String(), order.PendingRefundAmount.String())
	}

	remark := truncateStr(strings.TrimSpace(in.Remark), 500)
	if pr == nil {
		completedCnt, cErr := l.svcCtx.PartialRefundModel.CountRefundedByOrderNo(l.ctx, order.OrderNo)
		if cErr != nil {
			return nil, status.Errorf(codes.Internal, "count completed partial refunds: %v", cErr)
		}
		pr = &model.TPayoutPartialRefund{
			RefundNo:                   l.svcCtx.IDGen.Next("PR"),
			IdempotentKey:              fmt.Sprintf("PARTIAL_REFUND:%s:%d", order.OrderNo, completedCnt+1),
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
			UpstreamVerifyNote:         truncateStr(verifyNote, 500),
			Status:                     int64(statemachine.PartialRefundStatusProcessing), // 2: 已核实待双人复核放行
			OperatorType:               2,
			OperatorId:                 int64(in.OperatorId),
			Remark:                     remark,
		}
		res, err := l.svcCtx.PartialRefundModel.Insert(l.ctx, pr)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert partial refund submission: %v", err)
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			pr.Id = id
		}
	} else {
		if int32(pr.Status) != statemachine.PartialRefundStatusPending {
			return nil, status.Errorf(codes.FailedPrecondition, "partial refund task %s is in status %d, cannot submit", pr.RefundNo, pr.Status)
		}
		updated := *pr
		updated.RefundAmount = refundAmt
		updated.UpstreamRefundStatus = 2
		updated.UpstreamVerifyNote = truncateStr(verifyNote, 500)
		updated.Status = int64(statemachine.PartialRefundStatusProcessing)
		updated.OperatorType = 2
		updated.OperatorId = int64(in.OperatorId)
		updated.ReviewerId = 0
		updated.Remark = remark
		won, err := l.svcCtx.PartialRefundModel.UpdateStatusCAS(l.ctx, &updated, int64(statemachine.PartialRefundStatusPending))
		if err != nil {
			return nil, status.Errorf(codes.Internal, "submit partial refund cas: %v", err)
		}
		if !won {
			return nil, status.Error(codes.FailedPrecondition, "partial refund task was concurrently modified; please refresh")
		}
		pr = &updated
	}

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
		ResultCode:   "PARTIAL_REFUND_SUBMITTED",
		Remark:       fmt.Sprintf("submitted partial refund %s (amt=%s, verify=%s) awaiting checker approval", pr.RefundNo, refundAmt.String(), truncateStr(verifyNote, 120)),
	})

	return &pb.ProcessPartialRefundResp{
		RefundNo:       pr.RefundNo,
		Status:         int32(pr.Status),
		RefundedAmount: pr.RefundAmount.String(),
	}, nil
}

// handleApprove 阶段 2（Checker）：强校验双人复核互斥（reviewer != operator）、凭证非空，执行动态 SubSeq 账务解冻并在分次退回时自动续建工单。
func (l *ProcessPartialRefundLogic) handleApprove(
	in *pb.ProcessPartialRefundReq,
	order *model.TPayoutOrder,
	pr *model.TPayoutPartialRefund,
) (*pb.ProcessPartialRefundResp, error) {
	if pr == nil {
		return nil, status.Error(codes.FailedPrecondition, "no submitted partial refund task found; maker must submit verification first")
	}
	if int32(pr.Status) != statemachine.PartialRefundStatusProcessing {
		return nil, status.Errorf(codes.FailedPrecondition, "partial refund task %s must be in PROCESSING(2) state awaiting review (current=%d)", pr.RefundNo, pr.Status)
	}
	if pr.OperatorId == 0 {
		return nil, status.Error(codes.FailedPrecondition, "partial refund task has no maker operator_id; must be submitted before approval")
	}
	// Maker-Checker 硬红线：复核放行人严禁与初审提交人为同一账号
	if uint64(pr.OperatorId) == in.OperatorId {
		return nil, status.Error(codes.PermissionDenied, "maker-checker violation: reviewer cannot be the same operator who submitted the partial refund")
	}
	verifyNote := firstNonEmpty(strings.TrimSpace(pr.UpstreamVerifyNote), strings.TrimSpace(in.UpstreamVerifyNote))
	if len(verifyNote) < 4 {
		return nil, status.Error(codes.InvalidArgument, "upstream_verify_note is required before approving partial refund")
	}

	refundAmt := money.RoundAmount(pr.RefundAmount)
	if !refundAmt.IsPositive() || refundAmt.GreaterThan(order.PendingRefundAmount) {
		return nil, status.Errorf(codes.FailedPrecondition, "refund_amount %s exceeds pending_refund_amount %s", refundAmt.String(), order.PendingRefundAmount.String())
	}

	// 动态计算递增 SubSeq（首次人工退回 = 2，二次分次退回 = 3，依次递增）与按工单隔离的幂等键，彻底解决分次退回冲突
	completedCnt, err := l.svcCtx.PartialRefundModel.CountRefundedByOrderNo(l.ctx, order.OrderNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "count completed partial refunds: %v", err)
	}
	subSeq := uint32(completedCnt + 2)
	ledgerIdemKey := "PAYOUT_PARTIAL_REFUND:" + pr.RefundNo

	sResp, err := l.svcCtx.LedgerRpc.SettlePayout(l.ctx, &ledgerpb.SettlePayoutReq{
		IdempotencyKey: ledgerIdemKey,
		OrderNo:        order.OrderNo,
		MerchantId:     uint64(order.MerchantId),
		Currency:       order.Currency,
		Outcome:        "PARTIAL_SUCCESS",
		DeductAmount:   "0",
		UnfreezeAmount: refundAmt.String(),
		MerchantFee:    "0",
		SubSeq:         subSeq,
		TraceId:        strings.TrimSpace(in.TraceId),
	})
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "ledger partial refund unfreeze failed: %v", err)
	}

	remainingAfter := money.RoundAmount(order.PendingRefundAmount.Sub(refundAmt))
	finalOrderRefStatus := int64(statemachine.PartialRefundStatusPending)
	if !remainingAfter.IsPositive() {
		finalOrderRefStatus = int64(statemachine.PartialRefundStatusRefunded)
	}
	ok, err := l.svcCtx.OrderModel.RecordPartialRefundCAS(l.ctx, order, refundAmt, finalOrderRefStatus)
	if err != nil || !ok {
		return nil, status.Errorf(codes.FailedPrecondition, "concurrent partial refund conflict: err=%v", err)
	}

	now := time.Now().UTC()
	donePR := *pr
	donePR.UpstreamRefundStatus = 2
	donePR.UpstreamVerifyNote = truncateStr(verifyNote, 500)
	donePR.Status = int64(statemachine.PartialRefundStatusRefunded)
	donePR.LedgerJournalNo = sResp.JournalNo
	donePR.ReviewerId = int64(in.OperatorId)
	donePR.ReviewedAt = sql.NullTime{Time: now, Valid: true}
	donePR.CompletedAt = sql.NullTime{Time: now, Valid: true}
	if rem := strings.TrimSpace(in.Remark); rem != "" {
		donePR.Remark = truncateStr(rem, 500)
	}
	if _, updErr := l.svcCtx.PartialRefundModel.UpdateStatusCAS(l.ctx, &donePR, int64(statemachine.PartialRefundStatusProcessing)); updErr != nil {
		l.Errorf("update partial refund task status failed refund_no=%s: %v", pr.RefundNo, updErr)
	}

	// 分次退回：若退后仍有剩余待退差额（remainingAfter > 0），自动生成下一笔待处理退回工单，确保余款可继续核实退回
	if remainingAfter.IsPositive() {
		nextNo := l.svcCtx.IDGen.Next("PR")
		nextIdemKey := fmt.Sprintf("PARTIAL_REFUND:%s:%d", order.OrderNo, subSeq)
		if _, insErr := l.svcCtx.PartialRefundModel.Insert(l.ctx, &model.TPayoutPartialRefund{
			RefundNo:                   nextNo,
			IdempotentKey:              nextIdemKey,
			OrderNo:                    order.OrderNo,
			MerchantId:                 order.MerchantId,
			MerchantNo:                 order.MerchantNo,
			MerchantOrderNo:            order.MerchantOrderNo,
			ChannelCode:                order.ChannelCode,
			Currency:                   order.Currency,
			ApplyAmount:                order.ApplyAmount,
			SuccessAmount:              order.SuccessAmount,
			FailedAmount:               order.FailedAmount,
			RefundAmount:               remainingAfter,
			HandleMode:                 int64(statemachine.PartialRefundModeManual),
			ChannelAutoRefundSupported: 0,
			UpstreamRefundStatus:       1, // 1: 等待上游退回核实
			Status:                     int64(statemachine.PartialRefundStatusPending),
			OperatorType:               1,
			Remark:                     fmt.Sprintf("auto-created for remaining balance after %s", pr.RefundNo),
		}); insErr != nil {
			l.Errorf("insert follow-up split partial refund task failed order_no=%s remain=%s: %v", order.OrderNo, remainingAfter.String(), insErr)
		}
	}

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
		Remark:       fmt.Sprintf("approved partial refund %s (maker=%d, checker=%d, amt=%s, sub_seq=%d) -> journal=%s", pr.RefundNo, pr.OperatorId, in.OperatorId, refundAmt.String(), subSeq, sResp.JournalNo),
	})
	writePayoutOutbox(l.ctx, l.svcCtx, "trade.payout.partial_refunded", pr.RefundNo, map[string]any{
		"refund_no":        pr.RefundNo,
		"order_no":         order.OrderNo,
		"merchant_id":      order.MerchantId,
		"currency":         order.Currency,
		"refund_amount":    refundAmt.String(),
		"remaining_amount": remainingAfter.String(),
		"sub_seq":          subSeq,
		"operator_id":      pr.OperatorId,
		"reviewer_id":      in.OperatorId,
		"ledger_journal":   sResp.JournalNo,
	})

	return &pb.ProcessPartialRefundResp{
		RefundNo:        pr.RefundNo,
		Status:          int32(statemachine.PartialRefundStatusRefunded),
		RefundedAmount:  refundAmt.String(),
		LedgerJournalNo: sResp.JournalNo,
	}, nil
}

// handleReject 阶段 2 驳回（Checker）：将待复核工单退回 PENDING(1) 并清空初审人，方便重新核实回单与金额。
func (l *ProcessPartialRefundLogic) handleReject(
	in *pb.ProcessPartialRefundReq,
	order *model.TPayoutOrder,
	pr *model.TPayoutPartialRefund,
) (*pb.ProcessPartialRefundResp, error) {
	if pr == nil || int32(pr.Status) != statemachine.PartialRefundStatusProcessing {
		return nil, status.Error(codes.FailedPrecondition, "only PROCESSING(2) partial refund task can be rejected")
	}
	if pr.OperatorId > 0 && uint64(pr.OperatorId) == in.OperatorId {
		return nil, status.Error(codes.PermissionDenied, "maker-checker violation: reviewer cannot reject own submission as checker")
	}
	reason := firstNonEmpty(strings.TrimSpace(in.Remark), "rejected by checker; please re-verify upstream receipt")
	now := time.Now().UTC()
	reverted := *pr
	reverted.Status = int64(statemachine.PartialRefundStatusPending)
	reverted.UpstreamRefundStatus = 1
	reverted.OperatorId = 0
	reverted.ReviewerId = int64(in.OperatorId)
	reverted.ReviewedAt = sql.NullTime{Time: now, Valid: true}
	reverted.FailReason = truncateStr(reason, 500)
	reverted.Remark = truncateStr(reason, 500)

	won, err := l.svcCtx.PartialRefundModel.UpdateStatusCAS(l.ctx, &reverted, int64(statemachine.PartialRefundStatusProcessing))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reject partial refund cas: %v", err)
	}
	if !won {
		return nil, status.Error(codes.FailedPrecondition, "partial refund task was concurrently modified; please refresh")
	}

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
		ResultCode:   "PARTIAL_REFUND_REJECTED",
		Remark:       fmt.Sprintf("rejected partial refund %s -> back to PENDING: %s", pr.RefundNo, reason),
	})

	return &pb.ProcessPartialRefundResp{
		RefundNo:       pr.RefundNo,
		Status:         int32(statemachine.PartialRefundStatusPending),
		RefundedAmount: "0",
	}, nil
}
