package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	ledgerpb "trade_go/app/ledger/rpc/pb"
	notifypb "trade_go/app/notify/rpc/pb"
	"trade_go/app/payin/fee"
	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
	"trade_go/pkg/money"
	"trade_go/pkg/outbox"
)

// orderToPB 将代收订单数据库模型转换为标准 Protobuf 响应结构。
func orderToPB(o *model.TPayinOrder) *pb.PayinOrderInfo {
	if o == nil {
		return nil
	}
	paidAt := ""
	if o.PaidAt.Valid {
		paidAt = o.PaidAt.Time.UTC().Format(time.RFC3339)
	}
	return &pb.PayinOrderInfo{
		Id:               uint64(o.Id),
		OrderNo:          o.OrderNo,
		MerchantOrderNo:  o.MerchantOrderNo,
		MerchantId:       uint64(o.MerchantId),
		AppId:            uint64(o.AppId),
		MethodCode:       o.MethodCode,
		CountryCode:      o.CountryCode,
		Currency:         o.Currency,
		Amount:           o.Amount.String(),
		MerchantFee:      o.MerchantFee.String(),
		ChannelCode:      o.ChannelCode,
		ChannelOrderNo:   o.ChannelOrderNo,
		Status:           int32(o.Status),
		NotifyStatus:     int32(o.NotifyStatus),
		PayUrl:           o.CheckoutUrl,
		CreatedAt:        o.CreatedAt.UTC().Format(time.RFC3339),
		MerchantNo:       o.MerchantNo,
		ActualPaidAmount: o.ActualPaidAmount.String(),
		ChannelCostFee:   o.ChannelCostFee.String(),
		PlatformProfit:   o.PlatformProfit.String(),
		SettleAmount:     o.SettleAmount.String(),
		RefundedAmount:   o.RefundedAmount.String(),
		AccountCode:      o.AccountCode,
		ChannelProductId: uint64(o.ChannelProductId),
		LedgerStatus:     int32(o.LedgerStatus),
		StdErrorCode:     o.StdErrorCode,
		RawErrorCode:     o.RawErrorCode,
		FailReason:       o.FailReason,
		PaidAt:           paidAt,
		NotifyUrl:        o.NotifyUrl,
		ReturnUrl:        o.ReturnUrl,
		RiskScore:        int32(o.RiskScore),
		RiskDecision:     int32(o.RiskDecision),
		DisputedAmount:   o.DisputedAmount.String(),
		TradeMode:        int32(o.TradeMode),
		MemberId:         o.MemberId,
		PayerName:        o.PayerName,
		PayerEmail:       o.PayerEmail,
		ClientIp:         o.ClientIp,
		FeeRuleSnapshot:  o.FeeRuleSnapshot,
		AgentCommission:  o.AgentCommission.String(),
	}
}

// parseQueryTime 兼容 RFC3339、datetime-local 与标准 SQL 时间格式并统一归一化为 UTC。
func parseQueryTime(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func normalizePage(page, pageSize int64) (int64, int64) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

// loadActiveFeeRules 读取指定费用场景下所有启用中的商户收费规则并转换为纯领域模型。
func loadActiveFeeRules(ctx context.Context, svcCtx *svc.ServiceContext, feeScene int32) ([]fee.Rule, error) {
	var rows []model.TPayinFeeRule
	err := svcCtx.DB.QueryRowsCtx(ctx, &rows,
		"SELECT `id`,`rule_code`,`target_type`,`target_value`,`fee_scene`,`method_code`,`country_code`,`currency`,`channel_code`,`calc_mode`,`rate`,`fixed_fee`,`min_fee`,`max_fee`,`fee_currency`,`priority`,`effective_at`,`expired_at`,`version`,`status`,`remark`,`created_at`,`updated_at` FROM `t_payin_fee_rule` WHERE `fee_scene` = ? AND `status` = 1 ORDER BY `priority` ASC, `id` ASC",
		feeScene,
	)
	if err != nil {
		return nil, err
	}
	out := make([]fee.Rule, 0, len(rows))
	for _, r := range rows {
		var exp *time.Time
		if r.ExpiredAt.Valid {
			t := r.ExpiredAt.Time.UTC()
			exp = &t
		}
		out = append(out, fee.Rule{
			RuleCode:    r.RuleCode,
			TargetType:  int32(r.TargetType),
			TargetValue: r.TargetValue,
			FeeScene:    int32(r.FeeScene),
			MethodCode:  r.MethodCode,
			CountryCode: r.CountryCode,
			Currency:    r.Currency,
			ChannelCode: r.ChannelCode,
			CalcMode:    int32(r.CalcMode),
			Rate:        r.Rate,
			FixedFee:    r.FixedFee,
			MinFee:      r.MinFee,
			MaxFee:      r.MaxFee,
			FeeCurrency: r.FeeCurrency,
			Priority:    r.Priority,
			EffectiveAt: r.EffectiveAt.UTC(),
			ExpiredAt:   exp,
			Version:     uint64(r.Version),
			Status:      int32(r.Status),
		})
	}
	return out, nil
}

// appendOrderLog 记录代收订单状态变更轨迹（最佳努力写库，不中断核心交易）。
func appendOrderLog(ctx context.Context, svcCtx *svc.ServiceContext, rec *model.TPayinOrderLog) {
	if rec == nil {
		return
	}
	rec.Remark = truncateStr(rec.Remark, 500)
	if _, err := svcCtx.OrderLogModel.Insert(ctx, rec); err != nil {
		logx.WithContext(ctx).Errorf("insert t_payin_order_log failed order_no=%s: %v", rec.OrderNo, err)
	}
}

// writePayinOutbox 将代收领域事件写入 trade_payin.t_outbox_event 供异步消费。
func writePayinOutbox(ctx context.Context, svcCtx *svc.ServiceContext, topic, eventKey string, payloadObj any) {
	if err := outbox.InsertSessionTx(ctx, svcCtx.DB, svcCtx.IDGen.Next("EV"), topic, eventKey, payloadObj); err != nil {
		logx.WithContext(ctx).Errorf("save payin outbox failed topic=%s key=%s: %v", topic, eventKey, err)
	}
}

// recordCreateFail 将未成功拉起上游或前置校验失败的下单请求落库 t_payin_create_fail 供运营排查。
func recordCreateFail(ctx context.Context, svcCtx *svc.ServiceContext, rec *model.TPayinCreateFail) {
	if rec == nil {
		return
	}
	if rec.FailNo == "" {
		rec.FailNo = svcCtx.IDGen.Next("CF")
	}
	if rec.IdempotentKey == "" {
		rec.IdempotentKey = fmt.Sprintf("%d:%s:%d", rec.MerchantId, rec.MerchantOrderNo, rec.FailStage)
	}
	rec.FailReason = truncateStr(rec.FailReason, 500)
	if _, err := svcCtx.CreateFailModel.Insert(ctx, rec); err != nil {
		// 同幂等键重复失败不再报错
		logx.WithContext(ctx).Infof("record t_payin_create_fail skipped or failed key=%s: %v", rec.IdempotentKey, err)
		return
	}
	writePayinOutbox(ctx, svcCtx, outbox.TopicPayinCreateFailed, rec.FailNo, map[string]any{
		"fail_no":           rec.FailNo,
		"biz_type":          1,
		"merchant_id":       rec.MerchantId,
		"merchant_no":       rec.MerchantNo,
		"merchant_order_no": rec.MerchantOrderNo,
		"order_no":          rec.OrderNo,
		"channel_code":      rec.ChannelCode,
		"method_code":       rec.MethodCode,
		"currency":          rec.Currency,
		"amount":            rec.Amount.String(),
		"fail_stage":        rec.FailStage,
		"std_error_code":    rec.StdErrorCode,
		"raw_error_code":    rec.RawErrorCode,
		"fail_reason":       rec.FailReason,
		"occurred_at":       time.Now().UTC().Format(time.RFC3339Nano),
	})
}

// transitionInput 描述一次驱动代收主订单状态机推进的标准化事件（来自同步响应、上游异步回调或主动查单）。
type transitionInput struct {
	TraceID        string
	EventType      int32 // 2:上游提交响应; 3:上游异步回调; 4:定时同步; 5:人工同步
	OperatorType   int32 // 1:系统; 2:上游回调; 3:运营人员
	OperatorID     uint64
	ChannelOrderNo string
	StandardStatus string // PENDING / AUTHORIZED / SUCCESS / FINAL_FAIL / CLOSED / VOIDED / UNKNOWN
	PaidAmount     string
	ChannelLogID   uint64
	StdErrorCode   string
	RawErrorCode   string
	FailReason     string
}

// applyPayinTransition 统一执行代收订单状态机 CAS 推进、成功入账（ledger_rpc.CreditPayin）、
// 轨迹落库（t_payin_order_log）、Outbox 发布与商户异步回调入队（notify_rpc.EnqueueWebhook）。
// 具备完全幂等性与并发安全：
//   - 若并发回调与查单同时到达，仅 CAS 命中的一方完成状态变更；
//   - 若订单已置为 SUCCESS 但上次入账失败（ledger_status=0），重推回调将自动补做入账与通知。
func applyPayinTransition(ctx context.Context, svcCtx *svc.ServiceContext, order *model.TPayinOrder, in transitionInput) (bool, int32, error) {
	targetStatus, actionable := statemachine.MapChannelStandardStatus(in.StandardStatus)
	if !actionable {
		// UNKNOWN 状态绝不推进终态，仅记录观察日志
		appendOrderLog(ctx, svcCtx, &model.TPayinOrderLog{
			OrderNo:      order.OrderNo,
			MerchantId:   order.MerchantId,
			EventType:    int64(in.EventType),
			FromStatus:   order.Status,
			ToStatus:     order.Status,
			ChannelCode:  order.ChannelCode,
			ChannelLogId: int64(in.ChannelLogID),
			OperatorType: int64(in.OperatorType),
			OperatorId:   int64(in.OperatorID),
			TraceId:      in.TraceID,
			ResultCode:   "UNKNOWN",
			Remark:       fmt.Sprintf("upstream returned non-actionable status %q, keep current status", in.StandardStatus),
		})
		return false, int32(order.Status), nil
	}

	fromStatus := int32(order.Status)
	transitioned := false

	// 资金安全红线：已关闭（CLOSED）或已失败（FAILED）的订单收到上游迟到 SUCCESS 回调时，
	// 严禁静默丢弃返回 200 ACK！必须落盘异常审计轨迹并可靠写入 Outbox 长款/掉单告警事件。
	if (fromStatus == statemachine.OrderStatusClosed || fromStatus == statemachine.OrderStatusFailed) &&
		targetStatus == statemachine.OrderStatusSuccess {
		paidStr := strings.TrimSpace(in.PaidAmount)
		if paidStr == "" {
			paidStr = order.Amount.String()
		}
		appendOrderLog(ctx, svcCtx, &model.TPayinOrderLog{
			OrderNo:      order.OrderNo,
			MerchantId:   order.MerchantId,
			EventType:    int64(in.EventType),
			FromStatus:   int64(fromStatus),
			ToStatus:     int64(fromStatus),
			ChannelCode:  order.ChannelCode,
			ChannelLogId: int64(in.ChannelLogID),
			OperatorType: int64(in.OperatorType),
			OperatorId:   int64(in.OperatorID),
			TraceId:      in.TraceID,
			ResultCode:   "LATE_SUCCESS_ON_CLOSED",
			Remark: fmt.Sprintf("ALERT: received late upstream SUCCESS on %s order (ch_order=%s paid=%s %s); manual reconciliation required",
				statemachine.OrderStatusName(fromStatus), firstNonEmpty(in.ChannelOrderNo, order.ChannelOrderNo), paidStr, order.Currency),
		})
		if outErr := outbox.InsertSessionTx(ctx, svcCtx.DB, svcCtx.IDGen.Next("EV"), "trade.payin.late_success_on_closed", order.OrderNo, map[string]any{
			"order_no":         order.OrderNo,
			"merchant_id":      order.MerchantId,
			"merchant_no":      order.MerchantNo,
			"merchant_order_no": order.MerchantOrderNo,
			"channel_code":     order.ChannelCode,
			"account_code":     order.AccountCode,
			"channel_order_no": firstNonEmpty(in.ChannelOrderNo, order.ChannelOrderNo),
			"current_status":   statemachine.OrderStatusName(fromStatus),
			"paid_amount":      paidStr,
			"currency":         order.Currency,
			"channel_log_id":   in.ChannelLogID,
			"trace_id":         in.TraceID,
			"occurred_at":      time.Now().UTC().Format(time.RFC3339Nano),
		}); outErr != nil {
			return false, fromStatus, status.Errorf(codes.Unavailable, "persist late_success_on_closed alert outbox failed: %v", outErr)
		}
		return false, fromStatus, nil
	}

	if statemachine.CanTransition(fromStatus, targetStatus) {
		updated := *order
		updated.Status = int64(targetStatus)
		if chNo := strings.TrimSpace(in.ChannelOrderNo); chNo != "" {
			updated.ChannelOrderNo = chNo
		}
		if in.StdErrorCode != "" {
			updated.StdErrorCode = truncateStr(in.StdErrorCode, 64)
		}
		if in.RawErrorCode != "" {
			updated.RawErrorCode = truncateStr(in.RawErrorCode, 128)
		}
		if in.FailReason != "" {
			updated.FailReason = truncateStr(in.FailReason, 500)
		}

		if targetStatus == statemachine.OrderStatusSuccess {
			paidAmt := order.Amount
			if strings.TrimSpace(in.PaidAmount) != "" {
				parsed, err := money.Parse(in.PaidAmount)
				if err != nil {
					return false, fromStatus, status.Errorf(codes.InvalidArgument, "invalid paid_amount %q: %v", in.PaidAmount, err)
				}
				if parsed.IsPositive() {
					paidAmt = money.RoundAmount(parsed)
				}
			}
			updated.ActualPaidAmount = paidAmt
			// 若实付金额与下单金额一致，沿用下单预计算手续费；若实付金额不同则按相同规则重新核对结算净额
			if !paidAmt.Equal(order.Amount) {
				if rules, err := loadActiveFeeRules(ctx, svcCtx, fee.ScenePayinSuccess); err == nil {
					res := fee.Calculate(fee.CalcInput{
						FeeScene:     fee.ScenePayinSuccess,
						MerchantID:   uint64(order.MerchantId),
						AppID:        uint64(order.AppId),
						BusinessType: order.BusinessType,
						MethodCode:   order.MethodCode,
						CountryCode:  order.CountryCode,
						Currency:     order.Currency,
						ChannelCode:  order.ChannelCode,
						Amount:       paidAmt,
					}, rules)
					if res.Matched {
						updated.MerchantFee = res.FeeAmount
					}
				}
			}
			updated.SettleAmount = money.RoundAmount(updated.ActualPaidAmount.Sub(updated.MerchantFee))
			updated.PlatformProfit = money.RoundAmount(updated.MerchantFee.Sub(updated.ChannelCostFee).Sub(updated.AgentCommission).Add(updated.ChannelRebate))
			updated.PaidAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
		}

		ok, err := svcCtx.OrderModel.UpdateStatusCAS(ctx, &updated, int64(fromStatus))
		if err != nil {
			return false, fromStatus, status.Errorf(codes.Internal, "update payin order status cas: %v", err)
		}
		if !ok {
			// 被并发请求抢先推进：回查最新状态后继续幂等补偿检查
			latest, findErr := svcCtx.OrderModel.FindOneByOrderNo(ctx, order.OrderNo)
			if findErr != nil {
				return false, fromStatus, status.Errorf(codes.Internal, "reload payin order after cas miss: %v", findErr)
			}
			*order = *latest
		} else {
			*order = updated
			transitioned = true
			appendOrderLog(ctx, svcCtx, &model.TPayinOrderLog{
				OrderNo:      order.OrderNo,
				MerchantId:   order.MerchantId,
				EventType:    int64(in.EventType),
				FromStatus:   int64(fromStatus),
				ToStatus:     order.Status,
				ChannelCode:  order.ChannelCode,
				ChannelLogId: int64(in.ChannelLogID),
				OperatorType: int64(in.OperatorType),
				OperatorId:   int64(in.OperatorID),
				TraceId:      in.TraceID,
				ResultCode:   firstNonEmpty(in.StdErrorCode, statemachine.OrderStatusName(targetStatus)),
				Remark:       firstNonEmpty(in.FailReason, fmt.Sprintf("status transitioned %d -> %d", fromStatus, targetStatus)),
			})
		}
	}

	// 成功终态：严格确保 ledger_rpc.CreditPayin 强幂等入账成功（若入账失败必须返回错误，触发上游重推回调防止漏账！）
	if int32(order.Status) == statemachine.OrderStatusSuccess && int32(order.LedgerStatus) == statemachine.LedgerStatusUncredited {
		if svcCtx.LedgerRpc != nil {
			creditAmt := order.ActualPaidAmount
			if !creditAmt.IsPositive() {
				creditAmt = order.Amount
			}
			_, err := svcCtx.LedgerRpc.CreditPayin(ctx, &ledgerpb.CreditPayinReq{
				IdempotencyKey: "PAYIN_CREDIT:" + order.OrderNo,
				OrderNo:        order.OrderNo,
				MerchantId:     uint64(order.MerchantId),
				Currency:       order.Currency,
				OrderAmount:    creditAmt.String(),
				MerchantFee:    order.MerchantFee.String(),
				TraceId:        in.TraceID,
			})
			if err != nil {
				return transitioned, int32(order.Status), status.Errorf(codes.Unavailable, "ledger CreditPayin failed (retry required): %v", err)
			}
			order.LedgerStatus = int64(statemachine.LedgerStatusCredited)
			if updErr := svcCtx.OrderModel.Update(ctx, order); updErr != nil {
				logx.WithContext(ctx).Errorf("mark payin ledger_status=1 failed order_no=%s: %v", order.OrderNo, updErr)
			}
		}
	}

	// 预授权冻结成功（AUTHORIZED）：记录 Outbox 并在卡扩展表标记待请款状态，通知商户 PAYIN_AUTHORIZED
	if int32(order.Status) == statemachine.OrderStatusAuthorized && transitioned {
		authAmt := order.Amount
		capPending := CardCaptureStatusPending
		upsertPayinCardExt(ctx, svcCtx, order, cardExtPatch{
			AuthorizedAmount: &authAmt,
			CaptureStatus:    &capPending,
		})
		writePayinOutbox(ctx, svcCtx, "trade.payin.authorized", order.OrderNo, map[string]any{
			"order_no":          order.OrderNo,
			"merchant_id":       order.MerchantId,
			"merchant_no":       order.MerchantNo,
			"merchant_order_no": order.MerchantOrderNo,
			"currency":          order.Currency,
			"amount":            order.Amount.String(),
			"status":            statemachine.OrderStatusName(int32(order.Status)),
			"trace_id":          in.TraceID,
			"occurred_at":       time.Now().UTC().Format(time.RFC3339Nano),
		})
		if strings.TrimSpace(order.NotifyUrl) != "" && svcCtx.NotifyRpc != nil {
			enqueueMerchantPayinNotify(ctx, svcCtx, order, "PAYIN_AUTHORIZED", in.TraceID)
		}
	}

	// 终态（成功 / 失败 / 预授权已撤销）时写 Outbox 并触发商户异步回调通知
	if int32(order.Status) == statemachine.OrderStatusSuccess ||
		int32(order.Status) == statemachine.OrderStatusFailed ||
		int32(order.Status) == statemachine.OrderStatusVoided {
		eventType := "PAYIN_SUCCESS"
		topic := "trade.payin.succeeded"
		switch int32(order.Status) {
		case statemachine.OrderStatusFailed:
			eventType = "PAYIN_FAIL"
			topic = "trade.payin.failed"
		case statemachine.OrderStatusVoided:
			eventType = "PAYIN_VOIDED"
			topic = "trade.payin.voided"
		}
		if transitioned {
			writePayinOutbox(ctx, svcCtx, topic, order.OrderNo, map[string]any{
				"order_no":           order.OrderNo,
				"merchant_id":        order.MerchantId,
				"merchant_no":        order.MerchantNo,
				"app_id":             order.AppId,
				"merchant_order_no":  order.MerchantOrderNo,
				"channel_code":       order.ChannelCode,
				"account_code":       order.AccountCode,
				"channel_product_id": order.ChannelProductId,
				"method_code":        order.MethodCode,
				"country_code":       order.CountryCode,
				"currency":           order.Currency,
				"amount":             order.Amount.String(),
				"actual_paid_amount": order.ActualPaidAmount.String(),
				"merchant_fee":       order.MerchantFee.String(),
				"channel_cost_fee":   order.ChannelCostFee.String(),
				"agent_commission":   order.AgentCommission.String(),
				"channel_rebate":     order.ChannelRebate.String(),
				"platform_profit":    order.PlatformProfit.String(),
				"settle_amount":      order.SettleAmount.String(),
				"status":             statemachine.OrderStatusName(int32(order.Status)),
				"std_error_code":     order.StdErrorCode,
				"trace_id":           in.TraceID,
				"occurred_at":        time.Now().UTC().Format(time.RFC3339Nano),
			})
		}
		if (int32(order.NotifyStatus) == statemachine.NotifyStatusNone || transitioned) && strings.TrimSpace(order.NotifyUrl) != "" && svcCtx.NotifyRpc != nil {
			enqueueMerchantPayinNotify(ctx, svcCtx, order, eventType, in.TraceID)
		}
	}

	return transitioned, int32(order.Status), nil
}

// enqueueMerchantPayinNotify 构造标准化商户代收回调报文并交给 notify-rpc 投递与阶梯重试。
func enqueueMerchantPayinNotify(ctx context.Context, svcCtx *svc.ServiceContext, order *model.TPayinOrder, eventType, traceID string) {
	payload, _ := json.Marshal(map[string]any{
		"event_type":         eventType,
		"order_no":           order.OrderNo,
		"merchant_no":        order.MerchantNo,
		"merchant_order_no":  order.MerchantOrderNo,
		"method_code":        order.MethodCode,
		"country_code":       order.CountryCode,
		"currency":           order.Currency,
		"amount":             order.Amount.String(),
		"actual_paid_amount": order.ActualPaidAmount.String(),
		"merchant_fee":       order.MerchantFee.String(),
		"status":             statemachine.OrderStatusName(int32(order.Status)),
		"std_error_code":     order.StdErrorCode,
		"fail_reason":        order.FailReason,
		"extra_param":        order.ExtraParam,
		"paid_at":            formatNullTime(order.PaidAt),
	})
	resp, err := svcCtx.NotifyRpc.EnqueueWebhook(ctx, &notifypb.EnqueueWebhookReq{
		TraceId:         traceID,
		BizType:         1, // 1: 代收
		EventType:       eventType,
		OrderNo:         order.OrderNo,
		MerchantOrderNo: order.MerchantOrderNo,
		MerchantId:      uint64(order.MerchantId),
		AppId:           uint64(order.AppId),
		NotifyUrl:       order.NotifyUrl,
		SignType:        "HMAC-SHA256",
		PayloadJson:     string(payload),
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("enqueue merchant payin notify failed order_no=%s: %v", order.OrderNo, err)
		return
	}
	if changed, err := svcCtx.OrderModel.SetNotifyStatus(ctx, order, statemachine.NotifyStatusSending); err == nil && changed {
	order.NotifyStatus = int64(statemachine.NotifyStatusSending)
	}
	appendOrderLog(ctx, svcCtx, &model.TPayinOrderLog{
		OrderNo:      order.OrderNo,
		MerchantId:   order.MerchantId,
		EventType:    int64(statemachine.EventMerchantNotify),
		FromStatus:   order.Status,
		ToStatus:     order.Status,
		ChannelCode:  order.ChannelCode,
		NotifyNo:     resp.NotifyNo,
		OperatorType: 1,
		TraceId:      traceID,
		ResultCode:   eventType,
		Remark:       "enqueued merchant webhook " + resp.NotifyNo,
	})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
