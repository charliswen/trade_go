package logic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/fee"
	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
	"trade_go/pkg/idgen"
	"trade_go/pkg/money"
)

// CreatePayinPreDisputeLogic 负责幂等创建预拒付（RDR/Ethoca）案件：
// 按 (channel_code, upstream_event_id) 防重 -> 自动匹配原单 -> 核算预拒付处理费 ->
// 可选联动触发自动退款 -> 调用 ledger 扣费 -> 写入时间轴与 Outbox 事件。
type CreatePayinPreDisputeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreatePayinPreDisputeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePayinPreDisputeLogic {
	return &CreatePayinPreDisputeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreatePayinPreDisputeLogic) CreatePayinPreDispute(in *pb.CreatePayinPreDisputeReq) (*pb.CreatePayinPreDisputeResp, error) {
	channelCode := strings.TrimSpace(in.ChannelCode)
	upstreamCaseNo := strings.TrimSpace(in.UpstreamCaseNo)
	upstreamEventID := strings.TrimSpace(in.UpstreamEventId)
	orderNo := strings.TrimSpace(in.OrderNo)
	channelOrderNo := strings.TrimSpace(in.ChannelOrderNo)
	merchantOrderNo := strings.TrimSpace(in.MerchantOrderNo)

	// 先尝试匹配原代收订单，便于在手工登记/批量导入仅传 order_no 时自动补齐 channel_code 与币种
	order, err := matchPayinOrder(l.ctx, l.svcCtx, channelCode, orderNo, channelOrderNo, merchantOrderNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "match original payin order: %v", err)
	}
	if channelCode == "" && order != nil {
		channelCode = order.ChannelCode
	}
	if channelCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code is required when original order is not matched")
	}
	if upstreamEventID == "" {
		if upstreamCaseNo != "" {
			upstreamEventID = "CASE:" + upstreamCaseNo
		} else if order != nil {
			upstreamEventID = fmt.Sprintf("MANUAL:%s:%d", order.OrderNo, time.Now().UTC().UnixNano())
		} else {
			return nil, status.Error(codes.InvalidArgument, "upstream_event_id or upstream_case_no or order_no is required")
		}
	}

	// 1. 按 (channel_code, upstream_event_id) 幂等防重
	if existing, fErr := l.svcCtx.PreDisputeModel.FindOneByChannelCodeUpstreamEventId(l.ctx, channelCode, upstreamEventID); fErr == nil && existing != nil {
		return &pb.CreatePayinPreDisputeResp{
			Item:         preDisputeToPB(existing),
			Deduplicated: true,
		}, nil
	} else if fErr != nil && !errors.Is(fErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "check existing pre-dispute: %v", fErr)
	}

	preAmt, err := parseOptionalDecimal(in.PreDisputeAmount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid pre_dispute_amount: %v", err)
	}
	chCost, err := parseOptionalDecimal(in.ChannelCostFee)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid channel_cost_fee: %v", err)
	}

	now := time.Now().UTC()
	rec := &model.TPayinPreDispute{
		PreDisputeNo:     l.svcCtx.IDGen.Next(idgen.PrefixPreDispute),
		ChannelCode:      channelCode,
		UpstreamCaseNo:   truncateStr(upstreamCaseNo, 128),
		UpstreamEventId:  truncateStr(upstreamEventID, 128),
		MatchStatus:      int64(statemachine.MatchStatusManualPending),
		OrderNo:          orderNo,
		MerchantOrderNo:  merchantOrderNo,
		CardScheme:       strings.ToUpper(strings.TrimSpace(in.CardScheme)),
		Currency:         strings.ToUpper(strings.TrimSpace(in.Currency)),
		PreDisputeAmount: preAmt,
		ReasonCode:       truncateStr(strings.TrimSpace(in.ReasonCode), 64),
		ReasonDesc:       truncateStr(strings.TrimSpace(in.ReasonDesc), 500),
		NotifiedAt:       parseOptionalTime(in.NotifiedAt, now),
		HandleMode:       2, // 默认运营人工跟进
		RefundStatus:     int64(statemachine.PreDisputeRefundNone),
		ChannelCostFee:   chCost,
		DeductStatus:     int64(statemachine.DeductStatusNone),
		Status:           int64(statemachine.PreDisputeStatusPending),
		OperatorId:       int64(in.OperatorId),
	}
	if strings.TrimSpace(in.RawPayload) != "" {
		rec.RawPayload = sql.NullString{String: truncateStr(strings.TrimSpace(in.RawPayload), 4000), Valid: true}
	}
	if in.AutoRefund {
		rec.HandleMode = 1 // 自动退款拦截
	}

	if order != nil {
		rec.MatchStatus = int64(statemachine.MatchStatusAuto)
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
		// 计算预拒付处理费（fee_scene = 4）
		feeAmt, ruleSnap := calcDisputeSceneFee(l.ctx, l.svcCtx, fee.ScenePreDispute, order, rec.PreDisputeAmount, chCost)
		rec.PreDisputeFee = feeAmt
		rec.FeeRuleSnapshot = ruleSnap
		rec.MerchantDeductAmount = money.RoundAmount(feeAmt)
		if feeAmt.IsPositive() {
			rec.DeductStatus = int64(statemachine.DeductStatusPending)
		}
	}

	res, err := l.svcCtx.PreDisputeModel.Insert(l.ctx, rec)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert pre-dispute: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		rec.Id = id
	}
	rec.CreatedAt = now
	rec.UpdatedAt = now

	triggerSrc := int64(3) // 3: 上游通知
	if in.OperatorId > 0 {
		triggerSrc = 2 // 2: 运营人工登记/导入
	}
	insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypePreDispute, rec.PreDisputeNo, rec.OrderNo, rec.MerchantId,
		"CREATE", "INIT", preDisputeStatusName(rec.Status), triggerSrc, int64(in.OperatorId),
		fmt.Sprintf("channel=%s case=%s match=%d amount=%s %s", rec.ChannelCode, rec.UpstreamCaseNo, rec.MatchStatus, rec.PreDisputeAmount.String(), rec.Currency))

	// 2. 已匹配原单且存在预拒付处理费时，立即幂等扣费（失败不回滚案件本身，留待运营重试）
	if order != nil && rec.PreDisputeFee.IsPositive() {
		if dErr := deductPreDisputeFee(l.ctx, l.svcCtx, rec, strings.TrimSpace(in.TraceId)); dErr != nil {
			l.Errorf("pre-dispute %s fee deduct failed: %v", rec.PreDisputeNo, dErr)
		} else {
			insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypePreDispute, rec.PreDisputeNo, rec.OrderNo, rec.MerchantId,
				"DEDUCT", "", "", 1, int64(in.OperatorId),
				fmt.Sprintf("fee=%s journal=%s pending_deduct=%s", rec.PreDisputeFee.String(), rec.LedgerJournalNo, rec.PendingDeductNo))
		}
	}

	// 3. 若开启 auto_refund 且原单已匹配为成功状态，自动联动发起预拒付退款拦截
	if in.AutoRefund && order != nil {
		triggerPreDisputeAutoRefund(l.ctx, l.svcCtx, rec, order, strings.TrimSpace(in.TraceId), int64(in.OperatorId))
	}

	_ = l.svcCtx.PreDisputeModel.Update(l.ctx, rec)

	writePayinOutbox(l.ctx, l.svcCtx, "trade.payin.pre_dispute_created", rec.PreDisputeNo, map[string]any{
		"pre_dispute_no":     rec.PreDisputeNo,
		"order_no":           rec.OrderNo,
		"merchant_id":        rec.MerchantId,
		"channel_code":       rec.ChannelCode,
		"currency":           rec.Currency,
		"pre_dispute_amount": rec.PreDisputeAmount.String(),
		"pre_dispute_fee":    rec.PreDisputeFee.String(),
		"status":             rec.Status,
		"trace_id":           strings.TrimSpace(in.TraceId),
	})

	return &pb.CreatePayinPreDisputeResp{
		Item:         preDisputeToPB(rec),
		Deduplicated: false,
	}, nil
}

// triggerPreDisputeAutoRefund 联动 CreateRefundLogic 发起预拒付自动退款（reason_type=4），
// 退款失败时将案件标记为 REFUND_FAILED 提醒运营人工介入，绝不自动关单。
func triggerPreDisputeAutoRefund(ctx context.Context, svcCtx *svc.ServiceContext, rec *model.TPayinPreDispute, order *model.TPayinOrder, traceID string, operatorID int64) {
	if rec.RefundNo != "" && rec.RefundStatus == int64(statemachine.PreDisputeRefundSuccess) {
		return
	}
	refundAmt := rec.PreDisputeAmount
	if !refundAmt.IsPositive() {
		refundAmt = order.ActualPaidAmount
		if !refundAmt.IsPositive() {
			refundAmt = order.Amount
		}
	}
	// 不超过原单当前剩余可退额度
	paidBase := order.ActualPaidAmount
	if !paidBase.IsPositive() {
		paidBase = order.Amount
	}
	remaining := money.RoundAmount(paidBase.Sub(order.RefundedAmount))
	if remaining.LessThanOrEqual(decimal.Zero) {
		rec.RefundStatus = int64(statemachine.PreDisputeRefundFailed)
		rec.RefundFailReason = "original order has no remaining refundable balance"
		rec.Status = int64(statemachine.PreDisputeStatusRefundFailed)
		return
	}
	if refundAmt.GreaterThan(remaining) {
		refundAmt = remaining
	}

	before := preDisputeStatusName(rec.Status)
	refResp, err := NewCreateRefundLogic(ctx, svcCtx).CreateRefund(&pb.CreateRefundReq{
		TraceId:            traceID,
		IdempotentKey:      "PRE_DISPUTE_REFUND:" + rec.PreDisputeNo,
		OrderNo:            order.OrderNo,
		RefundAmount:       refundAmt.String(),
		ReasonType:         4, // 4: 预拒付自动退款
		ReasonDetail:       fmt.Sprintf("预拒付 %s 联动自动退款", rec.PreDisputeNo),
		OperatorId:         uint64(operatorID),
		OperatorType:       1,
		SourcePreDisputeNo: rec.PreDisputeNo,
	})
	if err != nil {
		rec.RefundStatus = int64(statemachine.PreDisputeRefundFailed)
		rec.RefundFailReason = truncateStr(err.Error(), 500)
		rec.Status = int64(statemachine.PreDisputeStatusRefundFailed)
		insertCaseTimeline(ctx, svcCtx, statemachine.CaseTypePreDispute, rec.PreDisputeNo, rec.OrderNo, rec.MerchantId,
			"REFUND", before, preDisputeStatusName(rec.Status), 1, operatorID, "auto refund failed: "+rec.RefundFailReason)
		return
	}
	rec.RefundNo = refResp.RefundNo
	rec.RefundAmount = refundAmt
	switch refResp.Status {
	case statemachine.RefundStatusSuccess:
		rec.RefundStatus = int64(statemachine.PreDisputeRefundSuccess)
		rec.Status = int64(statemachine.PreDisputeStatusResolved)
		rec.ResolvedAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
	case statemachine.RefundStatusFailed:
		rec.RefundStatus = int64(statemachine.PreDisputeRefundFailed)
		rec.Status = int64(statemachine.PreDisputeStatusRefundFailed)
	default:
		rec.RefundStatus = int64(statemachine.PreDisputeRefundPending)
		rec.Status = int64(statemachine.PreDisputeStatusAutoRefunding)
	}
	insertCaseTimeline(ctx, svcCtx, statemachine.CaseTypePreDispute, rec.PreDisputeNo, rec.OrderNo, rec.MerchantId,
		"REFUND", before, preDisputeStatusName(rec.Status), 1, operatorID,
		fmt.Sprintf("refund_no=%s amount=%s refund_status=%d", rec.RefundNo, refundAmt.String(), refResp.Status))
}
