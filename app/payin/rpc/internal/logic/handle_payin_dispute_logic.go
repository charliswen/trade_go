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

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
)

// HandlePayinDisputeLogic 负责正式拒付案件处置：
// 提交抗辩证据、人工匹配原单、标记胜诉/败诉/商户接受/已撤销以及重试账务扣款。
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

	before := disputeStatusName(rec.Status)
	remark := truncateStr(strings.TrimSpace(in.Remark), 500)
	now := time.Now().UTC()

	switch action {
	case "match_order":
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
		_ = deductDisputeAmounts(l.ctx, l.svcCtx, rec, strings.TrimSpace(in.TraceId))
		rec.OperatorId = int64(in.OperatorId)
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
			"MATCH", before, disputeStatusName(rec.Status), 2, int64(in.OperatorId),
			firstNonEmpty(remark, "manually matched order "+order.OrderNo))

	case "submit_evidence":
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
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
			"SUBMIT_EVIDENCE", before, disputeStatusName(rec.Status), 2, int64(in.OperatorId),
			firstNonEmpty(remark, "evidence submitted"))

	case "mark_won":
		rec.Status = int64(statemachine.DisputeStatusWon)
		rec.ClosedAt = sql.NullTime{Time: now, Valid: true}
		rec.OperatorId = int64(in.OperatorId)
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
			"STATUS_CHANGE", before, disputeStatusName(rec.Status), 2, int64(in.OperatorId),
			firstNonEmpty(remark, "dispute marked WON"))

	case "mark_lost":
		rec.Status = int64(statemachine.DisputeStatusLost)
		rec.ClosedAt = sql.NullTime{Time: now, Valid: true}
		rec.OperatorId = int64(in.OperatorId)
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
			"STATUS_CHANGE", before, disputeStatusName(rec.Status), 2, int64(in.OperatorId),
			firstNonEmpty(remark, "dispute marked LOST"))

	case "accept":
		rec.Status = int64(statemachine.DisputeStatusAccepted)
		rec.ClosedAt = sql.NullTime{Time: now, Valid: true}
		rec.OperatorId = int64(in.OperatorId)
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
			"STATUS_CHANGE", before, disputeStatusName(rec.Status), 2, int64(in.OperatorId),
			firstNonEmpty(remark, "merchant accepted dispute without representment"))

	case "withdraw":
		rec.Status = int64(statemachine.DisputeStatusWithdrawn)
		rec.CountInCbRate = 0
		rec.ClosedAt = sql.NullTime{Time: now, Valid: true}
		rec.OperatorId = int64(in.OperatorId)
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
			"STATUS_CHANGE", before, disputeStatusName(rec.Status), 2, int64(in.OperatorId),
			firstNonEmpty(remark, "dispute withdrawn by issuer/cardholder"))

	case "retry_deduct":
		if err := deductDisputeAmounts(l.ctx, l.svcCtx, rec, strings.TrimSpace(in.TraceId)); err != nil {
			_ = l.svcCtx.DisputeModel.Update(l.ctx, rec)
			return nil, err
		}
		rec.OperatorId = int64(in.OperatorId)
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
			"DEDUCT", before, disputeStatusName(rec.Status), 2, int64(in.OperatorId),
			fmt.Sprintf("retry deduct journal=%s pending=%s", rec.LedgerJournalNo, rec.PendingDeductNo))

	default:
		return nil, status.Errorf(codes.InvalidArgument, "unsupported dispute action %q", action)
	}

	if err := l.svcCtx.DisputeModel.Update(l.ctx, rec); err != nil {
		return nil, status.Errorf(codes.Internal, "update dispute: %v", err)
	}
	return &pb.HandlePayinDisputeResp{
		Item: disputeToPB(rec),
	}, nil
}
