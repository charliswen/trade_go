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

	"trade_go/app/payin/fee"
	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
	"trade_go/pkg/money"
)

// HandlePayinPreDisputeLogic 负责预拒付案件的人工处置：
// 触发自动退款拦截、人工匹配原单、标记已解决（不计拒付率）、转为正式拒付、重试扣费或关闭。
type HandlePayinPreDisputeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewHandlePayinPreDisputeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *HandlePayinPreDisputeLogic {
	return &HandlePayinPreDisputeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *HandlePayinPreDisputeLogic) HandlePayinPreDispute(in *pb.HandlePayinPreDisputeReq) (*pb.HandlePayinPreDisputeResp, error) {
	no := strings.TrimSpace(in.PreDisputeNo)
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if no == "" || action == "" {
		return nil, status.Error(codes.InvalidArgument, "pre_dispute_no and action are required")
	}

	rec, err := l.svcCtx.PreDisputeModel.FindOneByPreDisputeNo(l.ctx, no)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "pre-dispute case not found")
		}
		return nil, status.Errorf(codes.Internal, "query pre-dispute: %v", err)
	}

	before := preDisputeStatusName(rec.Status)
	remark := truncateStr(strings.TrimSpace(in.Remark), 500)
	convertedDisputeNo := rec.ConvertedDisputeNo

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
		rec.MatchStatus = int64(statemachine.MatchStatusManualMatched)
		rec.OrderNo = order.OrderNo
		rec.MerchantId = order.MerchantId
		rec.MerchantNo = order.MerchantNo
		rec.MerchantOrderNo = order.MerchantOrderNo
		rec.MethodCode = order.MethodCode
		if rec.Currency == "" {
			rec.Currency = order.Currency
		}
		paidBase := order.ActualPaidAmount
		if !paidBase.IsPositive() {
			paidBase = order.Amount
		}
		rec.OrderAmount = paidBase
		if !rec.PreDisputeAmount.IsPositive() {
			rec.PreDisputeAmount = paidBase
		}
		feeAmt, ruleSnap := calcDisputeSceneFee(l.ctx, l.svcCtx, fee.ScenePreDispute, order, rec.PreDisputeAmount, rec.ChannelCostFee)
		rec.PreDisputeFee = feeAmt
		rec.FeeRuleSnapshot = ruleSnap
		rec.MerchantDeductAmount = money.RoundAmount(feeAmt)
		if feeAmt.IsPositive() {
			rec.DeductStatus = int64(statemachine.DeductStatusPending)
			_ = deductPreDisputeFee(l.ctx, l.svcCtx, rec, strings.TrimSpace(in.TraceId))
		}
		rec.OperatorId = int64(in.OperatorId)
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypePreDispute, rec.PreDisputeNo, rec.OrderNo, rec.MerchantId,
			"MATCH", before, preDisputeStatusName(rec.Status), 2, int64(in.OperatorId),
			firstNonEmpty(remark, "manually matched order "+order.OrderNo))

	case "auto_refund":
		if rec.OrderNo == "" {
			return nil, status.Error(codes.FailedPrecondition, "pre-dispute is not matched to an original order")
		}
		order, oErr := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, rec.OrderNo)
		if oErr != nil {
			return nil, status.Errorf(codes.Internal, "load matched payin order: %v", oErr)
		}
		rec.HandleMode = 1
		rec.OperatorId = int64(in.OperatorId)
		triggerPreDisputeAutoRefund(l.ctx, l.svcCtx, rec, order, strings.TrimSpace(in.TraceId), int64(in.OperatorId))

	case "resolve":
		rec.Status = int64(statemachine.PreDisputeStatusResolved)
		rec.ResolvedAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
		rec.OperatorId = int64(in.OperatorId)
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypePreDispute, rec.PreDisputeNo, rec.OrderNo, rec.MerchantId,
			"STATUS_CHANGE", before, preDisputeStatusName(rec.Status), 2, int64(in.OperatorId),
			firstNonEmpty(remark, "marked resolved (excluded from formal CB rate)"))

	case "convert_dispute":
		if rec.ConvertedDisputeNo != "" {
			return &pb.HandlePayinPreDisputeResp{
				Item:               preDisputeToPB(rec),
				ConvertedDisputeNo: rec.ConvertedDisputeNo,
			}, nil
		}
		dispResp, dErr := NewCreatePayinDisputeLogic(l.ctx, l.svcCtx).CreatePayinDispute(&pb.CreatePayinDisputeReq{
			TraceId:            strings.TrimSpace(in.TraceId),
			ChannelCode:        rec.ChannelCode,
			UpstreamCaseNo:     rec.UpstreamCaseNo,
			UpstreamEventId:    "FROM_PRE:" + rec.PreDisputeNo,
			OrderNo:            rec.OrderNo,
			MerchantOrderNo:    rec.MerchantOrderNo,
			CardScheme:         rec.CardScheme,
			Currency:           rec.Currency,
			DisputeAmount:      rec.PreDisputeAmount.String(),
			ReasonCode:         rec.ReasonCode,
			ReasonDesc:         firstNonEmpty(remark, rec.ReasonDesc),
			SourcePreDisputeNo: rec.PreDisputeNo,
			OperatorId:         in.OperatorId,
		})
		if dErr != nil {
			return nil, dErr
		}
		convertedDisputeNo = dispResp.Item.DisputeNo
		rec.ConvertedDisputeNo = convertedDisputeNo
		rec.Status = int64(statemachine.PreDisputeStatusConvertedDispute)
		rec.OperatorId = int64(in.OperatorId)
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypePreDispute, rec.PreDisputeNo, rec.OrderNo, rec.MerchantId,
			"STATUS_CHANGE", before, preDisputeStatusName(rec.Status), 2, int64(in.OperatorId),
			fmt.Sprintf("converted to formal dispute %s %s", convertedDisputeNo, remark))

	case "retry_deduct":
		if err := deductPreDisputeFee(l.ctx, l.svcCtx, rec, strings.TrimSpace(in.TraceId)); err != nil {
			_ = l.svcCtx.PreDisputeModel.Update(l.ctx, rec)
			return nil, err
		}
		rec.OperatorId = int64(in.OperatorId)
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypePreDispute, rec.PreDisputeNo, rec.OrderNo, rec.MerchantId,
			"DEDUCT", before, preDisputeStatusName(rec.Status), 2, int64(in.OperatorId),
			fmt.Sprintf("retry deduct journal=%s pending=%s", rec.LedgerJournalNo, rec.PendingDeductNo))

	case "close":
		rec.Status = int64(statemachine.PreDisputeStatusClosed)
		rec.ResolvedAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
		rec.OperatorId = int64(in.OperatorId)
		insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypePreDispute, rec.PreDisputeNo, rec.OrderNo, rec.MerchantId,
			"STATUS_CHANGE", before, preDisputeStatusName(rec.Status), 2, int64(in.OperatorId),
			firstNonEmpty(remark, "closed by operator"))

	default:
		return nil, status.Errorf(codes.InvalidArgument, "unsupported pre-dispute action %q", action)
	}

	if err := l.svcCtx.PreDisputeModel.Update(l.ctx, rec); err != nil {
		return nil, status.Errorf(codes.Internal, "update pre-dispute: %v", err)
	}

	return &pb.HandlePayinPreDisputeResp{
		Item:               preDisputeToPB(rec),
		ConvertedDisputeNo: convertedDisputeNo,
	}, nil
}
