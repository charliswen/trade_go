package logic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/app/payin/fee"
	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
	"trade_go/pkg/money"
)

// preDisputeToPB 将预拒付数据库模型转换为 Protobuf 视图。
func preDisputeToPB(r *model.TPayinPreDispute) *pb.PayinPreDisputeInfo {
	if r == nil {
		return nil
	}
	resolvedAt := ""
	if r.ResolvedAt.Valid {
		resolvedAt = r.ResolvedAt.Time.UTC().Format(time.RFC3339)
	}
	return &pb.PayinPreDisputeInfo{
		Id:                   uint64(r.Id),
		PreDisputeNo:         r.PreDisputeNo,
		ChannelCode:          r.ChannelCode,
		UpstreamCaseNo:       r.UpstreamCaseNo,
		UpstreamEventId:      r.UpstreamEventId,
		MatchStatus:          int32(r.MatchStatus),
		OrderNo:              r.OrderNo,
		MerchantId:           uint64(r.MerchantId),
		MerchantNo:           r.MerchantNo,
		MerchantOrderNo:      r.MerchantOrderNo,
		CardScheme:           r.CardScheme,
		MethodCode:           r.MethodCode,
		Currency:             r.Currency,
		OrderAmount:          r.OrderAmount.String(),
		PreDisputeAmount:     r.PreDisputeAmount.String(),
		ReasonCode:           r.ReasonCode,
		ReasonDesc:           r.ReasonDesc,
		NotifiedAt:           r.NotifiedAt.UTC().Format(time.RFC3339),
		HandleMode:           int32(r.HandleMode),
		RefundNo:             r.RefundNo,
		RefundAmount:         r.RefundAmount.String(),
		RefundStatus:         int32(r.RefundStatus),
		RefundFailReason:     r.RefundFailReason,
		PreDisputeFee:        r.PreDisputeFee.String(),
		ChannelCostFee:       r.ChannelCostFee.String(),
		MerchantDeductAmount: r.MerchantDeductAmount.String(),
		DeductStatus:         int32(r.DeductStatus),
		LedgerJournalNo:      r.LedgerJournalNo,
		PendingDeductNo:      r.PendingDeductNo,
		Status:               int32(r.Status),
		ConvertedDisputeNo:   r.ConvertedDisputeNo,
		OperatorId:           uint64(r.OperatorId),
		ResolvedAt:           resolvedAt,
		CreatedAt:            r.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// disputeToPB 将正式拒付数据库模型转换为 Protobuf 视图。
func disputeToPB(r *model.TPayinDispute) *pb.PayinDisputeInfo {
	if r == nil {
		return nil
	}
	evidenceDueAt := ""
	if r.EvidenceDueAt.Valid {
		evidenceDueAt = r.EvidenceDueAt.Time.UTC().Format(time.RFC3339)
	}
	evidenceSubmittedAt := ""
	if r.EvidenceSubmittedAt.Valid {
		evidenceSubmittedAt = r.EvidenceSubmittedAt.Time.UTC().Format(time.RFC3339)
	}
	closedAt := ""
	if r.ClosedAt.Valid {
		closedAt = r.ClosedAt.Time.UTC().Format(time.RFC3339)
	}
	return &pb.PayinDisputeInfo{
		Id:                     uint64(r.Id),
		DisputeNo:              r.DisputeNo,
		ChannelCode:            r.ChannelCode,
		UpstreamCaseNo:         r.UpstreamCaseNo,
		UpstreamEventId:        r.UpstreamEventId,
		MatchStatus:            int32(r.MatchStatus),
		OrderNo:                r.OrderNo,
		MerchantId:             uint64(r.MerchantId),
		MerchantNo:             r.MerchantNo,
		MerchantOrderNo:        r.MerchantOrderNo,
		MemberId:               r.MemberId,
		CardScheme:             r.CardScheme,
		MethodCode:             r.MethodCode,
		Currency:               r.Currency,
		OrderAmount:            r.OrderAmount.String(),
		DisputeAmount:          r.DisputeAmount.String(),
		ReasonCode:             r.ReasonCode,
		ReasonDesc:             r.ReasonDesc,
		NotifiedAt:             r.NotifiedAt.UTC().Format(time.RFC3339),
		SourcePreDisputeNo:     r.SourcePreDisputeNo,
		IsAfterRefund:          r.IsAfterRefund == 1,
		RelatedRefundNo:        r.RelatedRefundNo,
		RefundedAmountSnapshot: r.RefundedAmountSnapshot.String(),
		SupportEvidence:        r.SupportEvidence == 1,
		EvidenceDueAt:          evidenceDueAt,
		EvidenceStatus:         int32(r.EvidenceStatus),
		EvidenceFiles:          r.EvidenceFiles.String,
		EvidenceSubmittedAt:    evidenceSubmittedAt,
		DisputePrincipalDeduct: r.DisputePrincipalDeduct.String(),
		DisputeFee:             r.DisputeFee.String(),
		ChannelCostFee:         r.ChannelCostFee.String(),
		MerchantDeductAmount:   r.MerchantDeductAmount.String(),
		DeductStatus:           int32(r.DeductStatus),
		LedgerJournalNo:        r.LedgerJournalNo,
		PendingDeductNo:        r.PendingDeductNo,
		ReverseJournalNo:       r.ReverseJournalNo,
		Status:                 int32(r.Status),
		CountInCbRate:          r.CountInCbRate == 1,
		OperatorId:             uint64(r.OperatorId),
		ClosedAt:               closedAt,
		CreatedAt:              r.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// timelineToPB 将案件时间轴数据库模型转换为 Protobuf 视图。
func timelineToPB(r *model.TPayinCaseTimeline) *pb.PayinCaseTimelineInfo {
	if r == nil {
		return nil
	}
	return &pb.PayinCaseTimelineInfo{
		Id:            uint64(r.Id),
		CaseType:      int32(r.CaseType),
		CaseNo:        r.CaseNo,
		OrderNo:       r.OrderNo,
		MerchantId:    uint64(r.MerchantId),
		Action:        r.Action,
		BeforeStatus:  r.BeforeStatus,
		AfterStatus:   r.AfterStatus,
		TriggerSource: int32(r.TriggerSource),
		OperatorId:    uint64(r.OperatorId),
		Detail:        r.Detail,
		CreatedAt:     r.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// matchPayinOrder 依次按平台订单号、上游渠道单号、商户订单号唯一匹配原始代收订单（带通道归属与歧义防串单校验）。
// 安全红线：
//   - 若指定 channelCode 与命中原单渠道不符，拒绝自动匹配；
//   - 按 channel_order_no 或 merchant_order_no 命中多条记录（跨商户同单号歧义）时返回 (nil, nil)，
//     落为「待人工匹配（MatchStatusManualPending）」且严禁自动扣款，杜绝跨商户串单误扣。
func matchPayinOrder(ctx context.Context, svcCtx *svc.ServiceContext, channelCode, orderNo, channelOrderNo, merchantOrderNo string) (*model.TPayinOrder, error) {
	ch := strings.TrimSpace(channelCode)
	if s := strings.TrimSpace(orderNo); s != "" {
		o, err := svcCtx.OrderModel.FindOneByOrderNo(ctx, s)
		if err == nil && o != nil {
			if ch != "" && o.ChannelCode != "" && !strings.EqualFold(o.ChannelCode, ch) {
				return nil, nil
			}
			return o, nil
		}
		if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, err
		}
	}
	if s := strings.TrimSpace(channelOrderNo); s != "" {
		var rows []model.TPayinOrder
		var err error
		if ch != "" {
			err = svcCtx.DB.QueryRowsCtx(ctx, &rows,
				"SELECT `id`,`order_no` FROM `t_payin_order` WHERE `channel_order_no` = ? AND `channel_code` = ? LIMIT 2", s, ch)
		} else {
			err = svcCtx.DB.QueryRowsCtx(ctx, &rows,
				"SELECT `id`,`order_no` FROM `t_payin_order` WHERE `channel_order_no` = ? LIMIT 2", s)
		}
		if err != nil {
			return nil, err
		}
		if len(rows) == 1 {
			return svcCtx.OrderModel.FindOneByOrderNo(ctx, rows[0].OrderNo)
		}
		// 命中多笔歧义订单时宁可转人工匹配，绝不任意取最新一条导致跨商户误扣
		if len(rows) > 1 {
			return nil, nil
		}
	}
	if s := strings.TrimSpace(merchantOrderNo); s != "" {
		var rows []model.TPayinOrder
		var err error
		if ch != "" {
			err = svcCtx.DB.QueryRowsCtx(ctx, &rows,
				"SELECT `id`,`order_no` FROM `t_payin_order` WHERE `merchant_order_no` = ? AND `channel_code` = ? LIMIT 2", s, ch)
		} else {
			err = svcCtx.DB.QueryRowsCtx(ctx, &rows,
				"SELECT `id`,`order_no` FROM `t_payin_order` WHERE `merchant_order_no` = ? LIMIT 2", s)
		}
		if err != nil {
			return nil, err
		}
		if len(rows) == 1 {
			return svcCtx.OrderModel.FindOneByOrderNo(ctx, rows[0].OrderNo)
		}
		if len(rows) > 1 {
			return nil, nil
		}
	}
	return nil, nil
}

// findLatestSuccessRefundNo 查找原代收订单最近一笔已成功的退款单号，用于「退款后转正式拒付」关联追踪。
func findLatestSuccessRefundNo(ctx context.Context, svcCtx *svc.ServiceContext, orderNo string) string {
	var refundNo string
	err := svcCtx.DB.QueryRowCtx(ctx, &refundNo,
		"SELECT `refund_no` FROM `t_payin_refund` WHERE `order_no` = ? AND `status` = ? ORDER BY `id` DESC LIMIT 1",
		orderNo, statemachine.RefundStatusSuccess,
	)
	if err != nil {
		return ""
	}
	return refundNo
}

// insertCaseTimeline 写入退款/预拒付/正式拒付操作时间轴（最佳努力记录，不中断主流程）。
func insertCaseTimeline(ctx context.Context, svcCtx *svc.ServiceContext, caseType int32, caseNo, orderNo string, merchantID int64, action, beforeStatus, afterStatus string, triggerSource, operatorID int64, detail string) {
	if svcCtx == nil || svcCtx.CaseTimelineModel == nil {
		return
	}
	_, _ = svcCtx.CaseTimelineModel.Insert(ctx, &model.TPayinCaseTimeline{
		CaseType:      int64(caseType),
		CaseNo:        caseNo,
		OrderNo:       orderNo,
		MerchantId:    merchantID,
		Action:        action,
		BeforeStatus:  beforeStatus,
		AfterStatus:   afterStatus,
		TriggerSource: triggerSource,
		OperatorId:    operatorID,
		Detail:        truncateStr(detail, 1000),
	})
}

// calcDisputeSceneFee 按商户生效维度与优先级计算预拒付（scene=4）或正式拒付（scene=5）处理费。
func calcDisputeSceneFee(ctx context.Context, svcCtx *svc.ServiceContext, scene int32, order *model.TPayinOrder, baseAmt, upstreamFee decimal.Decimal) (decimal.Decimal, string) {
	if order == nil {
		return decimal.Zero, ""
	}
	rules, err := loadActiveFeeRules(ctx, svcCtx, scene)
	if err != nil || len(rules) == 0 {
		return decimal.Zero, ""
	}
	res := fee.Calculate(fee.CalcInput{
		FeeScene:          scene,
		MerchantID:        uint64(order.MerchantId),
		AppID:             uint64(order.AppId),
		BusinessType:      order.BusinessType,
		MethodCode:        order.MethodCode,
		CountryCode:       order.CountryCode,
		Currency:          order.Currency,
		ChannelCode:       order.ChannelCode,
		Amount:            baseAmt,
		UpstreamActualFee: upstreamFee,
	}, rules)
	if !res.Matched {
		return decimal.Zero, ""
	}
	return money.RoundAmount(res.FeeAmount), truncateStr(res.RuleSnapshot, 250)
}

// deductPreDisputeFee 幂等调用 ledger-rpc.DeductForDispute 扣除预拒付处理费（余额不足自动转入待补扣队列）。
func deductPreDisputeFee(ctx context.Context, svcCtx *svc.ServiceContext, rec *model.TPayinPreDispute, traceID string) error {
	if rec.MerchantId <= 0 || rec.MatchStatus == int64(statemachine.MatchStatusManualPending) {
		return nil
	}
	if !rec.PreDisputeFee.IsPositive() {
		rec.DeductStatus = int64(statemachine.DeductStatusNone)
		return nil
	}
	if rec.DeductStatus == int64(statemachine.DeductStatusDeducted) || rec.DeductStatus == int64(statemachine.DeductStatusPendingMakeup) {
		return nil
	}
	if svcCtx.LedgerRpc == nil {
		rec.DeductStatus = int64(statemachine.DeductStatusPending)
		return nil
	}
	resp, err := svcCtx.LedgerRpc.DeductForDispute(ctx, &ledgerpb.DeductForDisputeReq{
		IdempotencyKey:     "PRE_DISPUTE_FEE:" + rec.PreDisputeNo,
		SourceType:         3, // 3: 预拒付费
		BizNo:              rec.PreDisputeNo,
		MerchantId:         uint64(rec.MerchantId),
		Currency:           rec.Currency,
		Amount:             rec.PreDisputeFee.String(),
		FeeAmount:          "0",
		AllowPendingDeduct: true,
		TraceId:            traceID,
	})
	if err != nil {
		rec.DeductStatus = int64(statemachine.DeductStatusFailed)
		return status.Errorf(codes.Unavailable, "ledger DeductForDispute (pre-dispute) failed: %v", err)
	}
	rec.LedgerJournalNo = resp.JournalNo
	rec.PendingDeductNo = resp.PendingDeductNo
	if resp.PendingDeductNo != "" {
		rec.DeductStatus = int64(statemachine.DeductStatusPendingMakeup)
	} else {
		rec.DeductStatus = int64(statemachine.DeductStatusDeducted)
	}
	return nil
}

// deductDisputeAmounts 幂等调用 ledger-rpc.DeductForDispute 扣除正式拒付本金与处理费。
// 资金安全红线：
//   - 未匹配原单（MatchStatusManualPending）严禁自动扣款；
//   - 已退款转争议订单（IsAfterRefund=1 且 principal=0）仅扣处理费（source_type=6），杜绝重复扣除本金。
func deductDisputeAmounts(ctx context.Context, svcCtx *svc.ServiceContext, rec *model.TPayinDispute, traceID string) error {
	if rec.MerchantId <= 0 || rec.MatchStatus == int64(statemachine.MatchStatusManualPending) {
		return nil
	}
	total := money.RoundAmount(rec.DisputePrincipalDeduct.Add(rec.DisputeFee))
	rec.MerchantDeductAmount = total
	if !total.IsPositive() {
		rec.DeductStatus = int64(statemachine.DeductStatusNone)
		return nil
	}
	if rec.DeductStatus == int64(statemachine.DeductStatusDeducted) ||
		rec.DeductStatus == int64(statemachine.DeductStatusPendingMakeup) ||
		rec.DeductStatus == int64(statemachine.DeductStatusReversed) {
		return nil
	}
	if svcCtx.LedgerRpc == nil {
		rec.DeductStatus = int64(statemachine.DeductStatusPending)
		return nil
	}

	sourceType := int32(4) // 4: 拒付本金（含 fee_amount）
	reqAmount := rec.DisputePrincipalDeduct
	reqFee := rec.DisputeFee
	if !reqAmount.IsPositive() {
		// 仅收拒付处理费（例如已全额退款后发生争议）
		if rec.IsAfterRefund == 1 {
			sourceType = 6 // 6: 退款转争议补扣费
		} else {
			sourceType = 5 // 5: 拒付费
		}
		reqAmount = rec.DisputeFee
		reqFee = decimal.Zero
	}

	resp, err := svcCtx.LedgerRpc.DeductForDispute(ctx, &ledgerpb.DeductForDisputeReq{
		IdempotencyKey:     "DISPUTE_DEDUCT:" + rec.DisputeNo,
		SourceType:         sourceType,
		BizNo:              rec.DisputeNo,
		MerchantId:         uint64(rec.MerchantId),
		Currency:           rec.Currency,
		Amount:             reqAmount.String(),
		FeeAmount:          reqFee.String(),
		AllowPendingDeduct: true,
		TraceId:            traceID,
	})
	if err != nil {
		rec.DeductStatus = int64(statemachine.DeductStatusFailed)
		return status.Errorf(codes.Unavailable, "ledger DeductForDispute (dispute) failed: %v", err)
	}
	rec.LedgerJournalNo = resp.JournalNo
	rec.PendingDeductNo = resp.PendingDeductNo
	if resp.PendingDeductNo != "" {
		rec.DeductStatus = int64(statemachine.DeductStatusPendingMakeup)
	} else {
		rec.DeductStatus = int64(statemachine.DeductStatusDeducted)
	}
	return nil
}

func parseOptionalTime(raw string, fallback time.Time) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return fallback.UTC()
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return fallback.UTC()
}

func parseNullTime(raw string) sql.NullTime {
	s := strings.TrimSpace(raw)
	if s == "" {
		return sql.NullTime{}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return sql.NullTime{Time: t.UTC(), Valid: true}
		}
	}
	return sql.NullTime{}
}

func parseOptionalDecimal(raw string) (decimal.Decimal, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return decimal.Zero, nil
	}
	d, err := money.Parse(s)
	if err != nil {
		return decimal.Zero, fmt.Errorf("invalid decimal %q", raw)
	}
	if d.IsNegative() {
		return decimal.Zero, fmt.Errorf("negative decimal %q is not allowed", raw)
	}
	return money.RoundAmount(d), nil
}

func preDisputeStatusName(st int64) string {
	switch int32(st) {
	case statemachine.PreDisputeStatusPending:
		return "PENDING"
	case statemachine.PreDisputeStatusAutoRefunding:
		return "AUTO_REFUNDING"
	case statemachine.PreDisputeStatusRefundFailed:
		return "REFUND_FAILED"
	case statemachine.PreDisputeStatusResolved:
		return "RESOLVED"
	case statemachine.PreDisputeStatusConvertedDispute:
		return "CONVERTED_DISPUTE"
	case statemachine.PreDisputeStatusClosed:
		return "CLOSED"
	default:
		return "UNKNOWN"
	}
}

func disputeStatusName(st int64) string {
	switch int32(st) {
	case statemachine.DisputeStatusPending:
		return "PENDING"
	case statemachine.DisputeStatusRepresenting:
		return "REPRESENTING"
	case statemachine.DisputeStatusWon:
		return "WON"
	case statemachine.DisputeStatusLost:
		return "LOST"
	case statemachine.DisputeStatusAccepted:
		return "ACCEPTED"
	case statemachine.DisputeStatusWithdrawn:
		return "WITHDRAWN"
	default:
		return "UNKNOWN"
	}
}
