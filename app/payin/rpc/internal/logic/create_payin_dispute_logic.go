package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	notifypb "trade_go/app/notify/rpc/pb"
	"trade_go/app/payin/fee"
	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
	"trade_go/pkg/idgen"
	"trade_go/pkg/money"
)

// CreatePayinDisputeLogic 负责幂等创建正式拒付（Chargeback）案件：
// 按 (channel_code, upstream_event_id) 防重 -> 匹配原单 -> 识别「退款后转争议」防重复扣本金 ->
// 核算正式拒付处理费 -> 调 ledger 扣款（不足转待补扣）-> 累加原单拒付额 + 写时间轴/Outbox/商户通知。
type CreatePayinDisputeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreatePayinDisputeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePayinDisputeLogic {
	return &CreatePayinDisputeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreatePayinDisputeLogic) CreatePayinDispute(in *pb.CreatePayinDisputeReq) (*pb.CreatePayinDisputeResp, error) {
	channelCode := strings.TrimSpace(in.ChannelCode)
	upstreamCaseNo := strings.TrimSpace(in.UpstreamCaseNo)
	upstreamEventID := strings.TrimSpace(in.UpstreamEventId)
	orderNo := strings.TrimSpace(in.OrderNo)
	channelOrderNo := strings.TrimSpace(in.ChannelOrderNo)
	merchantOrderNo := strings.TrimSpace(in.MerchantOrderNo)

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
	if existing, fErr := l.svcCtx.DisputeModel.FindOneByChannelCodeUpstreamEventId(l.ctx, channelCode, upstreamEventID); fErr == nil && existing != nil {
		return &pb.CreatePayinDisputeResp{
			Item:         disputeToPB(existing),
			Deduplicated: true,
		}, nil
	} else if fErr != nil && !errors.Is(fErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "check existing dispute: %v", fErr)
	}

	dispAmt, err := parseOptionalDecimal(in.DisputeAmount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid dispute_amount: %v", err)
	}
	chCost, err := parseOptionalDecimal(in.ChannelCostFee)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid channel_cost_fee: %v", err)
	}

	now := time.Now().UTC()
	supportEvidence := int64(0)
	evidenceStatus := int64(statemachine.EvidenceStatusUnsupported)
	if in.SupportEvidence {
		supportEvidence = 1
		evidenceStatus = int64(statemachine.EvidenceStatusPending)
	}

	rec := &model.TPayinDispute{
		DisputeNo:          l.svcCtx.IDGen.Next(idgen.PrefixDispute),
		ChannelCode:        channelCode,
		UpstreamCaseNo:     truncateStr(upstreamCaseNo, 128),
		UpstreamEventId:    truncateStr(upstreamEventID, 128),
		MatchStatus:        int64(statemachine.MatchStatusManualPending),
		OrderNo:            orderNo,
		MerchantOrderNo:    merchantOrderNo,
		CardScheme:         strings.ToUpper(strings.TrimSpace(in.CardScheme)),
		Currency:           strings.ToUpper(strings.TrimSpace(in.Currency)),
		DisputeAmount:      dispAmt,
		ReasonCode:         truncateStr(strings.TrimSpace(in.ReasonCode), 64),
		ReasonDesc:         truncateStr(strings.TrimSpace(in.ReasonDesc), 500),
		NotifiedAt:         parseOptionalTime(in.NotifiedAt, now),
		SourcePreDisputeNo: truncateStr(strings.TrimSpace(in.SourcePreDisputeNo), 64),
		SupportEvidence:    supportEvidence,
		EvidenceDueAt:      parseNullTime(in.EvidenceDueAt),
		EvidenceStatus:     evidenceStatus,
		ChannelCostFee:     chCost,
		DeductStatus:       int64(statemachine.DeductStatusNone),
		Status:             int64(statemachine.DisputeStatusPending),
		CountInCbRate:      1,
		OperatorId:         int64(in.OperatorId),
	}
	if strings.TrimSpace(in.RawPayload) != "" {
		rec.RawPayload = sql.NullString{String: truncateStr(strings.TrimSpace(in.RawPayload), 4000), Valid: true}
	}

	if order != nil {
		applyMatchedOrderToDispute(l.ctx, l.svcCtx, rec, order, int64(statemachine.MatchStatusAuto))
	}

	res, err := l.svcCtx.DisputeModel.Insert(l.ctx, rec)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert dispute: %v", err)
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
	insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
		"CREATE", "INIT", disputeStatusName(rec.Status), triggerSrc, int64(in.OperatorId),
		fmt.Sprintf("channel=%s case=%s match=%d amount=%s %s is_after_refund=%d",
			rec.ChannelCode, rec.UpstreamCaseNo, rec.MatchStatus, rec.DisputeAmount.String(), rec.Currency, rec.IsAfterRefund))

	// 2. 已匹配原单时：累加原单拒付额 + 执行账务扣款 + 写商户回调
	if order != nil {
		if rec.DisputeAmount.IsPositive() {
			_, _ = l.svcCtx.OrderModel.IncrementDisputedAmountCAS(l.ctx, order, rec.DisputeAmount)
		}
		if dErr := deductDisputeAmounts(l.ctx, l.svcCtx, rec, strings.TrimSpace(in.TraceId)); dErr != nil {
			l.Errorf("dispute %s deduct failed: %v", rec.DisputeNo, dErr)
		} else if rec.MerchantDeductAmount.IsPositive() {
			insertCaseTimeline(l.ctx, l.svcCtx, statemachine.CaseTypeDispute, rec.DisputeNo, rec.OrderNo, rec.MerchantId,
				"DEDUCT", "", "", 1, int64(in.OperatorId),
				fmt.Sprintf("principal=%s fee=%s journal=%s pending_deduct=%s",
					rec.DisputePrincipalDeduct.String(), rec.DisputeFee.String(), rec.LedgerJournalNo, rec.PendingDeductNo))
		}
		_ = l.svcCtx.DisputeModel.Update(l.ctx, rec)

		if l.svcCtx.NotifyRpc != nil && strings.TrimSpace(order.NotifyUrl) != "" {
			payload, _ := json.Marshal(map[string]any{
				"event_type":      "DISPUTE_CREATED",
				"dispute_no":      rec.DisputeNo,
				"order_no":        order.OrderNo,
				"merchant_order_no": order.MerchantOrderNo,
				"currency":        rec.Currency,
				"dispute_amount":  rec.DisputeAmount.String(),
				"dispute_fee":     rec.DisputeFee.String(),
				"is_after_refund": rec.IsAfterRefund == 1,
				"reason_code":     rec.ReasonCode,
				"status":          disputeStatusName(rec.Status),
			})
			_, _ = l.svcCtx.NotifyRpc.EnqueueWebhook(l.ctx, &notifypb.EnqueueWebhookReq{
				TraceId:         strings.TrimSpace(in.TraceId),
				BizType:         4, // 4: 拒付
				EventType:       "DISPUTE_CREATED",
				OrderNo:         rec.DisputeNo,
				MerchantOrderNo: order.MerchantOrderNo,
				MerchantId:      uint64(order.MerchantId),
				AppId:           uint64(order.AppId),
				NotifyUrl:       order.NotifyUrl,
				SignType:        "HMAC-SHA256",
				PayloadJson:     string(payload),
			})
		}
	}

	writePayinOutbox(l.ctx, l.svcCtx, "trade.payin.dispute_created", rec.DisputeNo, map[string]any{
		"dispute_no":               rec.DisputeNo,
		"order_no":                 rec.OrderNo,
		"merchant_id":              rec.MerchantId,
		"channel_code":             rec.ChannelCode,
		"currency":                 rec.Currency,
		"dispute_amount":           rec.DisputeAmount.String(),
		"dispute_principal_deduct": rec.DisputePrincipalDeduct.String(),
		"dispute_fee":              rec.DisputeFee.String(),
		"is_after_refund":          rec.IsAfterRefund == 1,
		"deduct_status":            rec.DeductStatus,
		"trace_id":                 strings.TrimSpace(in.TraceId),
	})

	return &pb.CreatePayinDisputeResp{
		Item:         disputeToPB(rec),
		Deduplicated: false,
	}, nil
}

// applyMatchedOrderToDispute 将原代收订单快照与防重复扣本金（退款转争议）规则写入正式拒付记录。
func applyMatchedOrderToDispute(ctx context.Context, svcCtx *svc.ServiceContext, rec *model.TPayinDispute, order *model.TPayinOrder, matchStatus int64) {
	rec.MatchStatus = matchStatus
	rec.OrderNo = order.OrderNo
	rec.MerchantId = order.MerchantId
	rec.MerchantNo = order.MerchantNo
	rec.MerchantOrderNo = order.MerchantOrderNo
	rec.MemberId = order.MemberId
	rec.MethodCode = order.MethodCode
	if rec.Currency == "" {
		rec.Currency = order.Currency
	}
	paidBase := order.ActualPaidAmount
	if !paidBase.IsPositive() {
		paidBase = order.Amount
	}
	rec.OrderAmount = paidBase
	if !rec.DisputeAmount.IsPositive() {
		rec.DisputeAmount = paidBase
	}

	// 退款转争议识别：原单已存在成功退款金额时，扣除差额本金（全退则为 0）避免重复扣商户本金
	principalDeduct := rec.DisputeAmount
	if order.RefundedAmount.IsPositive() {
		rec.IsAfterRefund = 1
		rec.RefundedAmountSnapshot = order.RefundedAmount
		rec.RelatedRefundNo = findLatestSuccessRefundNo(ctx, svcCtx, order.OrderNo)
		diff := money.RoundAmount(rec.DisputeAmount.Sub(order.RefundedAmount))
		if diff.IsNegative() {
			principalDeduct = decimal.Zero
		} else {
			principalDeduct = diff
		}
	}
	rec.DisputePrincipalDeduct = money.RoundAmount(principalDeduct)

	feeAmt, ruleSnap := calcDisputeSceneFee(ctx, svcCtx, fee.SceneDispute, order, rec.DisputeAmount, rec.ChannelCostFee)
	rec.DisputeFee = feeAmt
	rec.FeeRuleSnapshot = ruleSnap
	rec.MerchantDeductAmount = money.RoundAmount(rec.DisputePrincipalDeduct.Add(feeAmt))
	if rec.MerchantDeductAmount.IsPositive() {
		rec.DeductStatus = int64(statemachine.DeductStatusPending)
	}
}
