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
	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
)

// HandlePayinDisputeLogic 负责正式拒付案件处置：
// 提交抗辩证据、人工匹配原单、标记胜诉（联动账务退还本金）/败诉/商户接受/已撤销（联动账务退还本金与清零拒付率）以及重试账务扣款。
type HandlePayinDisputeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewHandlePayinDisputeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *HandlePayinDisputeLogic {
	return &HandlePayinDisputeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func isDisputeTerminalStatus(st int64) bool {
	switch int32(st) {
	case statemachine.DisputeStatusWon,
		statemachine.DisputeStatusLost,
		statemachine.DisputeStatusAccepted,
		statemachine.DisputeStatusWithdrawn:
		return true
	default:
		return false
	}
}

func (l *HandlePayinDisputeLogic) HandlePayinDispute(in *pb.HandlePayinDisputeReq) (*pb.HandlePayinDisputeResp, error) {
	no := strings.TrimSpace(in.DisputeNo)
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if no == "" || action == "" {
		return nil, status.Error(codes.InvalidArgument, "dispute_no and action are required")
	}

	rec, err := l.svcCtx.DisputeModel.FindOneByDisputeNo(l.ctx, no)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "dispute case not found")
		}
		return nil, status.Errorf(codes.Internal, "query dispute: %v", err)
	}

	prevStatus := rec.Status
	before := disputeStatusName(rec.Status)
	remark := truncateStr(strings.TrimSpace(in.Remark), 500)
	traceID := strings.TrimSpace(in.TraceId)
	now := time.Now().UTC()

	switch action {
	case "match_order":
		if isDisputeTerminalStatus(rec.Status) {
			return nil, status.Errorf(codes.FailedPrecondition, "dispute %s is already terminal (%s)", rec.DisputeNo, before)
		}
		targetOrderNo := strings.TrimSpace(in.OrderNo)
		if targetOrderNo == "" {
			return nil, status.Error(codes.InvalidArgument, "order_no is required for match_order")
		}
		order, oErr := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, targetOrderNo)
		if oErr != nil {
			if errors.Is(oErr, model.ErrNotFound) {
				return nil, status.Error(codes.NotFound, "original payin order not found")
			}
			return nil, status.Errorf(codes.Internal, "query payin order: %v", oErr)
		}
		applyMatchedOrderToDispute(l.ctx, l.svcCtx, rec, order, int64(statemachine.MatchStatusManualMatched))
		if rec.DisputeAmount.IsPositive() {
			_, _ = l.svcCtx.OrderModel.IncrementDisputedAmountCAS(l.ctx, order, rec.DisputeAmount)
		}
		_ = deductDisputeAmounts(l.ctx, l.svcCtx, rec, traceID)
		rec.OperatorId = int64(in.OperatorId)
		if err := l.svcCtx.DisputeModel.Update(l.ctx, rec); err != nil {
			return nil, status.Errorf(codes.Internal, "update dispute after match_order: %v", err)
		}
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
			"MATCH", before, disputeStatusName(rec.Status), 2, int64(in.OperatorId),
			firstNonEmpty(remark, "manually matched order "+order.OrderNo))

	case "submit_evidence":
		if isDisputeTerminalStatus(rec.Status) {
			return nil, status.Errorf(codes.FailedPrecondition, "dispute %s is already terminal (%s)", rec.DisputeNo, before)
		}
		ev := strings.TrimSpace(in.EvidenceFiles)
		if ev == "" && remark == "" {
			return nil, status.Error(codes.InvalidArgument, "evidence_files or remark is required")
		}
		rec.SupportEvidence = 1
		rec.EvidenceStatus = int64(statemachine.EvidenceStatusSubmitted)
		rec.EvidenceSubmittedAt = sql.NullTime{Time: now, Valid: true}
		if ev != "" {
			rec.EvidenceFiles = sql.NullString{String: truncateStr(ev, 4000), Valid: true}
		}
		rec.Status = int64(statemachine.DisputeStatusRepresenting)
		rec.OperatorId = int64(in.OperatorId)
		won, casErr := l.svcCtx.DisputeModel.UpdateStatusCAS(l.ctx, rec, prevStatus)
		if casErr != nil {
			return nil, status.Errorf(codes.Internal, "submit dispute evidence cas: %v", casErr)
		}
		if !won {
			return nil, status.Error(codes.FailedPrecondition, "dispute status changed concurrently; please refresh")
		}
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
			"SUBMIT_EVIDENCE", before, disputeStatusName(rec.Status), 2, int64(in.OperatorId),
			firstNonEmpty(remark, "evidence submitted"))

	case "mark_won", "withdraw":
		targetStatus := int64(statemachine.DisputeStatusWon)
		defaultNote := "dispute marked WON; principal reversed to merchant"
		if action == "withdraw" {
			targetStatus = int64(statemachine.DisputeStatusWithdrawn)
			defaultNote = "dispute withdrawn by issuer/cardholder; principal reversed to merchant"
		}
		// 若已处于其他终态严禁覆写；若已处于同一终态且已完成冲正则幂等返回
		if isDisputeTerminalStatus(rec.Status) {
			if rec.Status != targetStatus {
				return nil, status.Errorf(codes.FailedPrecondition, "dispute %s is already terminal (%s), cannot transition to %s",
					rec.DisputeNo, before, disputeStatusName(targetStatus))
			}
			if rec.ReverseJournalNo != "" || (!rec.DisputePrincipalDeduct.IsPositive() && rec.PendingDeductNo == "") {
				return &pb.HandlePayinDisputeResp{Item: disputeToPB(rec)}, nil
			}
		}

		// 联动账务域执行强幂等本金冲正退还与待补扣单作废（先落账务凭证再推进终态，失败可安全重试）
		var revJournalNo, refundedAmt, canceledPendingAmt string
		needsReverse := rec.MerchantId > 0 &&
			rec.MatchStatus != int64(statemachine.MatchStatusManualPending) &&
			rec.ReverseJournalNo == "" &&
			(rec.DeductStatus == int64(statemachine.DeductStatusDeducted) || rec.DeductStatus == int64(statemachine.DeductStatusPendingMakeup)) &&
			(rec.DisputePrincipalDeduct.IsPositive() || rec.PendingDeductNo != "")
		if needsReverse {
			if l.svcCtx.LedgerRpc == nil {
				return nil, status.Error(codes.Unavailable, "ledger rpc is unavailable for dispute principal reversal")
			}
			revResp, revErr := l.svcCtx.LedgerRpc.ReverseDisputeDeduct(l.ctx, &ledgerpb.ReverseDisputeDeductReq{
				IdempotencyKey:        "DISPUTE_REVERSE:" + rec.DisputeNo,
				BizNo:                 rec.DisputeNo,
				MerchantId:            uint64(rec.MerchantId),
				Currency:              rec.Currency,
				PrincipalAmount:       rec.DisputePrincipalDeduct.String(),
				CancelPendingDeductNo: rec.PendingDeductNo,
				OperatorId:            in.OperatorId,
				Remark:                firstNonEmpty(remark, defaultNote),
				TraceId:               traceID,
			})
			if revErr != nil {
				return nil, status.Errorf(codes.Unavailable, "ledger ReverseDisputeDeduct failed (retry required): %v", revErr)
			}
			revJournalNo = revResp.JournalNo
			refundedAmt = revResp.RefundedAmount
			canceledPendingAmt = revResp.CanceledPendingAmount
			rec.ReverseJournalNo = revJournalNo
			rec.DeductStatus = int64(statemachine.DeductStatusReversed)
		}

		rec.Status = targetStatus
		rec.CountInCbRate = 0 // 胜诉或撤销均不计入商户拒付率分子
		rec.ClosedAt = sql.NullTime{Time: now, Valid: true}
		rec.OperatorId = int64(in.OperatorId)
		won, casErr := l.svcCtx.DisputeModel.UpdateStatusCAS(l.ctx, rec, prevStatus)
		if casErr != nil {
			return nil, status.Errorf(codes.Internal, "update dispute %s cas: %v", action, casErr)
		}
		if !won {
			return nil, status.Error(codes.FailedPrecondition, "dispute status changed concurrently; please refresh")
		}
		detail := firstNonEmpty(remark, defaultNote)
		if revJournalNo != "" || canceledPendingAmt != "" {
			detail = fmt.Sprintf("%s (reverse_journal=%s refunded=%s canceled_pending=%s)", detail, revJournalNo, refundedAmt, canceledPendingAmt)
		}
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
			"STATUS_CHANGE", before, disputeStatusName(rec.Status), 2, int64(in.OperatorId), detail)
		writePayinOutbox(l.ctx, l.svcCtx, "trade.payin.dispute_resolved", rec.DisputeNo, map[string]any{
			"dispute_no":         rec.DisputeNo,
			"order_no":           rec.OrderNo,
			"merchant_id":        rec.MerchantId,
			"status":             disputeStatusName(rec.Status),
			"reverse_journal_no": rec.ReverseJournalNo,
			"count_in_cb_rate":   false,
			"operator_id":        in.OperatorId,
			"trace_id":           traceID,
		})

	case "mark_lost", "accept":
		if isDisputeTerminalStatus(rec.Status) {
			return nil, status.Errorf(codes.FailedPrecondition, "dispute %s is already terminal (%s)", rec.DisputeNo, before)
		}
		if action == "mark_lost" {
			rec.Status = int64(statemachine.DisputeStatusLost)
		} else {
			rec.Status = int64(statemachine.DisputeStatusAccepted)
		}
		rec.ClosedAt = sql.NullTime{Time: now, Valid: true}
		rec.OperatorId = int64(in.OperatorId)
		won, casErr := l.svcCtx.DisputeModel.UpdateStatusCAS(l.ctx, rec, prevStatus)
		if casErr != nil {
			return nil, status.Errorf(codes.Internal, "update dispute %s cas: %v", action, casErr)
		}
		if !won {
			return nil, status.Error(codes.FailedPrecondition, "dispute status changed concurrently; please refresh")
		}
		defaultMsg := "dispute marked LOST"
		if action == "accept" {
			defaultMsg = "merchant accepted dispute without representment"
		}
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
			"STATUS_CHANGE", before, disputeStatusName(rec.Status), 2, int64(in.OperatorId),
			firstNonEmpty(remark, defaultMsg))

	case "retry_deduct":
		if rec.Status == int64(statemachine.DisputeStatusWon) || rec.Status == int64(statemachine.DisputeStatusWithdrawn) {
			return nil, status.Error(codes.FailedPrecondition, "cannot retry deduct on WON or WITHDRAWN dispute")
		}
		if err := deductDisputeAmounts(l.ctx, l.svcCtx, rec, traceID); err != nil {
			_ = l.svcCtx.DisputeModel.Update(l.ctx, rec)
			return nil, err
		}
		rec.OperatorId = int64(in.OperatorId)
		if err := l.svcCtx.DisputeModel.Update(l.ctx, rec); err != nil {
			return nil, status.Errorf(codes.Internal, "update dispute after retry_deduct: %v", err)
		}
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
			"DEDUCT", before, disputeStatusName(rec.Status), 2, int64(in.OperatorId),
			fmt.Sprintf("retry deduct journal=%s pending=%s", rec.LedgerJournalNo, rec.PendingDeductNo))

	default:
		return nil, status.Errorf(codes.InvalidArgument, "unsupported dispute action %q", action)
	}

	return &pb.HandlePayinDisputeResp{
		Item: disputeToPB(rec),
	}, nil
}
