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

	chpb "trade_go/app/channel/rpc/pb"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	merchantpb "trade_go/app/merchant/rpc/pb"
	notifypb "trade_go/app/notify/rpc/pb"
	"trade_go/app/payout/fee"
	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/app/payout/statemachine"
	"trade_go/pkg/mask"
	"trade_go/pkg/money"
	"trade_go/pkg/outbox"
	"trade_go/pkg/userprofile"
)

// orderToPB 将代付主订单模型转换为标准 Protobuf 响应结构。
func orderToPB(o *model.TPayoutOrder) *pb.PayoutOrderInfo {
	if o == nil {
		return nil
	}
	completedAt := ""
	if o.CompletedAt.Valid {
		completedAt = o.CompletedAt.Time.UTC().Format(time.RFC3339)
	}
	claimedAt := ""
	if o.ClaimedAt.Valid {
		claimedAt = o.ClaimedAt.Time.UTC().Format(time.RFC3339)
	}
	return &pb.PayoutOrderInfo{
		Id:                  uint64(o.Id),
		OrderNo:             o.OrderNo,
		MerchantOrderNo:     o.MerchantOrderNo,
		MerchantId:          uint64(o.MerchantId),
		AppId:               uint64(o.AppId),
		MethodCode:          o.MethodCode,
		CountryCode:         o.CountryCode,
		Currency:            o.Currency,
		ApplyAmount:         o.ApplyAmount.String(),
		SuccessAmount:       o.SuccessAmount.String(),
		FailedAmount:        o.FailedAmount.String(),
		MerchantFee:         o.MerchantFee.String(),
		ChannelCode:         o.ChannelCode,
		ChannelOrderNo:      o.ChannelOrderNo,
		Status:              int32(o.Status),
		NotifyStatus:        int32(o.NotifyStatus),
		CreatedAt:           o.CreatedAt.UTC().Format(time.RFC3339),
		MerchantNo:          o.MerchantNo,
		DeductMode:          int32(o.DeductMode),
		ActualDeductAmount:  o.ActualDeductAmount.String(),
		PayeeReceiveAmount:  o.PayeeReceiveAmount.String(),
		RefundedAmount:      o.RefundedAmount.String(),
		PendingRefundAmount: o.PendingRefundAmount.String(),
		ChannelCostFee:      o.ChannelCostFee.String(),
		PlatformProfit:      o.PlatformProfit.String(),
		AccountCode:         o.AccountCode,
		ChannelProductId:    uint64(o.ChannelProductId),
		FreezeNo:            o.FreezeNo,
		LedgerJournalNo:     o.LedgerJournalNo,
		PartialRefundMode:   int32(o.PartialRefundMode),
		PartialRefundStatus: int32(o.PartialRefundStatus),
		BankCode:            o.BankCode,
		PayeeAccount:        o.PayeeAccount,
		PayeeName:           o.PayeeName,
		DrawUrl:             o.DrawUrl,
		StdErrorCode:        o.StdErrorCode,
		RawErrorCode:        o.RawErrorCode,
		FailReason:          o.FailReason,
		NotifyUrl:           o.NotifyUrl,
		CompletedAt:         completedAt,
		BatchNo:             o.BatchNo,
		IsUnclaimed:         o.IsUnclaimed == 1,
		DrawToken:           o.DrawToken,
		ClaimedAt:           claimedAt,
		ReceiptFileKey:      o.ReceiptFileKey,
		ClientIp:            o.ClientIp,
	}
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

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func parseOptionalNonNegDecimal(raw string) (decimal.Decimal, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return decimal.Zero, nil
	}
	d, err := money.Parse(trimmed)
	if err != nil {
		return decimal.Zero, err
	}
	if d.IsNegative() {
		return decimal.Zero, errors.New("must be non-negative")
	}
	return money.RoundAmount(d), nil
}

func parseOptionalRate(raw string) (decimal.Decimal, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return decimal.Zero, nil
	}
	d, err := money.Parse(trimmed)
	if err != nil {
		return decimal.Zero, err
	}
	if d.IsNegative() || d.GreaterThan(decimal.NewFromInt(1)) {
		return decimal.Zero, errors.New("rate must be in [0, 1]")
	}
	return d, nil
}

// loadActiveFeeRules 读取指定场景全部生效中的商户代付收费规则。
func loadActiveFeeRules(ctx context.Context, svcCtx *svc.ServiceContext, feeScene int32) ([]fee.Rule, error) {
	var rows []model.TPayoutFeeRule
	err := svcCtx.DB.QueryRowsCtx(ctx, &rows,
		"SELECT `id`,`rule_code`,`target_type`,`target_value`,`fee_scene`,`method_code`,`country_code`,`currency`,`channel_code`,`tier_type`,`tier_min_amount`,`tier_max_amount`,`calc_mode`,`rate`,`fixed_fee`,`min_fee`,`max_fee`,`fee_currency`,`priority`,`effective_at`,`expired_at`,`version`,`status`,`remark`,`created_at`,`updated_at` FROM `t_payout_fee_rule` WHERE `fee_scene` = ? AND `status` = 1 ORDER BY `priority` ASC, `id` ASC",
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
			RuleCode:      r.RuleCode,
			TargetType:    int32(r.TargetType),
			TargetValue:   r.TargetValue,
			FeeScene:      int32(r.FeeScene),
			MethodCode:    r.MethodCode,
			CountryCode:   r.CountryCode,
			Currency:      r.Currency,
			ChannelCode:   r.ChannelCode,
			TierType:      int32(r.TierType),
			TierMinAmount: r.TierMinAmount,
			TierMaxAmount: r.TierMaxAmount,
			CalcMode:      int32(r.CalcMode),
			Rate:          r.Rate,
			FixedFee:      r.FixedFee,
			MinFee:        r.MinFee,
			MaxFee:        r.MaxFee,
			FeeCurrency:   r.FeeCurrency,
			Priority:      r.Priority,
			EffectiveAt:   r.EffectiveAt.UTC(),
			ExpiredAt:     exp,
			Version:       uint64(r.Version),
			Status:        int32(r.Status),
		})
	}
	return out, nil
}

// appendOrderLog 记录代付状态变更轨迹（最佳努力写库，不中断主流程）。
func appendOrderLog(ctx context.Context, svcCtx *svc.ServiceContext, rec *model.TPayoutOrderLog) {
	if rec == nil {
		return
	}
	rec.Remark = truncateStr(rec.Remark, 500)
	if _, err := svcCtx.OrderLogModel.Insert(ctx, rec); err != nil {
		logx.WithContext(ctx).Errorf("insert t_payout_order_log failed order_no=%s: %v", rec.OrderNo, err)
	}
}

// writePayoutOutbox 将代付领域事件原子写入 trade_payout.t_outbox_event。
func writePayoutOutbox(ctx context.Context, svcCtx *svc.ServiceContext, topic, eventKey string, payloadObj any) {
	if err := outbox.InsertSessionTx(ctx, svcCtx.DB, svcCtx.IDGen.Next("EV"), topic, eventKey, payloadObj); err != nil {
		logx.WithContext(ctx).Errorf("save payout outbox failed topic=%s key=%s: %v", topic, eventKey, err)
	}
}

// recordCreateFail 将下单前置校验/冻结失败/选路失败记录落库 t_payout_create_fail 供运营排查。
func recordCreateFail(ctx context.Context, svcCtx *svc.ServiceContext, rec *model.TPayoutCreateFail) {
	if rec == nil {
		return
	}
	if rec.FailNo == "" {
		rec.FailNo = svcCtx.IDGen.Next("PF")
	}
	if rec.IdempotentKey == "" {
		rec.IdempotentKey = fmt.Sprintf("%d:%s:%d", rec.MerchantId, rec.MerchantOrderNo, rec.FailStage)
	}
	// PCI DSS 兜底清洗：严禁明文卡号混入失败原因落库或进入 Outbox
	rec.FailReason = truncateStr(mask.SanitizeTextPAN(rec.FailReason), 500)
	if _, err := svcCtx.CreateFailModel.Insert(ctx, rec); err != nil {
		logx.WithContext(ctx).Infof("record t_payout_create_fail skipped key=%s: %v", rec.IdempotentKey, err)
		return
	}
	writePayoutOutbox(ctx, svcCtx, outbox.TopicPayoutCreateFailed, rec.FailNo, map[string]any{
		"fail_no":           rec.FailNo,
		"biz_type":          2,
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

// payoutUserContext 承载代付派发上游所需的平台统一用户编号、商户用户编号、标准化收款人资料，
// 以及仅存在于内存中的敏感转发字段（RawAccountNo / RawExtraJSON，用于卡出款零明文落库直传上游）。
type payoutUserContext struct {
	MemberID       string
	PlatformUserNo string
	Profile        userprofile.Profile
	RawAccountNo   string // 仅内存态透传（卡出款明文 PAN，绝不落库/不记日志）
	RawExtraJSON   string // 仅内存态透传（含 card_valid 等敏感字段，绝不落库）
}

// resolveDispatchUserContext 在异步/审批放行派发等未携带内存上下文的场景下，从订单表与商户用户档案恢复完整用户上下文。
func resolveDispatchUserContext(ctx context.Context, svcCtx *svc.ServiceContext, order *model.TPayoutOrder, provided *payoutUserContext) payoutUserContext {
	if provided != nil && strings.TrimSpace(provided.PlatformUserNo) != "" {
		return *provided
	}
	memberID, platformUserNo, _ := svcCtx.OrderModel.FindUserIdentityByOrderNo(ctx, order.OrderNo)
	incoming := userprofile.Profile{
		FullName:    order.PayeeName,
		Email:       order.PayeeEmail,
		Phone:       order.PayeePhone,
		CountryCode: order.CountryCode,
	}
	if memberID != "" && svcCtx.MerchantRpc != nil {
		if resp, err := svcCtx.MerchantRpc.ResolveEndUser(ctx, &merchantpb.ResolveEndUserReq{
			MerchantId:     uint64(order.MerchantId),
			MerchantUserId: memberID,
			UserSource:     1,
			CountryCode:    order.CountryCode,
			FullName:       order.PayeeName,
			Email:          order.PayeeEmail,
			Phone:          order.PayeePhone,
		}); err == nil && resp != nil && resp.User != nil {
			u := resp.User
			if platformUserNo == "" {
				platformUserNo = u.PlatformUserNo
			}
			return payoutUserContext{
				MemberID:       memberID,
				PlatformUserNo: platformUserNo,
				Profile: userprofile.Profile{
					FirstName:   u.FirstName,
					LastName:    u.LastName,
					FullName:    u.FullName,
					Email:       u.Email,
					Phone:       u.Phone,
					CountryCode: u.CountryCode,
					State:       u.State,
					City:        u.City,
					Street1:     u.Street1,
					PostalCode:  u.PostalCode,
					Birthday:    u.Birthday,
				},
			}
		}
	}
	seed := platformUserNo
	if seed == "" {
		seed = firstNonEmpty(memberID, order.OrderNo)
	}
	norm := userprofile.Normalize(seed, incoming)
	return payoutUserContext{
		MemberID:       memberID,
		PlatformUserNo: platformUserNo,
		Profile:        norm.Profile,
	}
}

// dispatchPayoutToChannel 在资金已冻结（freeze_no 非空）前提下，按路由候选向 channel-rpc 派发代付：
//   - 仅当上游返回明确终态失败（FINAL_FAIL + is_final_fail=true + allow_failover=true）时才切备通道；
//   - 若全部候选明确 FINAL_FAIL -> 推进 FAILED 并调 ledger.SettlePayout(FINAL_FAIL) 解冻退回；
//   - 若遇到网络超时 / RPC 错误 / UNKNOWN -> 严格保持 PROCESSING(3)，严禁解冻退回！
func dispatchPayoutToChannel(ctx context.Context, svcCtx *svc.ServiceContext, order *model.TPayoutOrder, candidates []*chpb.RouteCandidate, traceID string, t1UnixMs int64, userCtx *payoutUserContext) error {
	if len(candidates) == 0 {
		// 审批通过后重新选路兜底：先回查商户分组/代理链/MCC，确保分组策略与行业规则一致生效
		var (
			groupIDs   []uint64
			agentChain []uint64
			mcc        string
		)
		if svcCtx.MerchantRpc != nil {
			if acc, mErr := svcCtx.MerchantRpc.VerifyMerchantAccess(ctx, &merchantpb.VerifyMerchantAccessReq{
				MerchantId: uint64(order.MerchantId),
				AppId:      uint64(order.AppId),
				BizType:    2,
				Currency:   order.Currency,
			}); mErr == nil && acc != nil {
				groupIDs = acc.GroupIds
				agentChain = acc.AgentChain
				mcc = strings.TrimSpace(acc.Mcc)
			}
		}
		routeResp, err := svcCtx.ChannelRpc.SelectRoute(ctx, &chpb.SelectRouteReq{
			TraceId:      traceID,
			BizType:      2, // 2: 代付
			MerchantId:   uint64(order.MerchantId),
			AppId:        uint64(order.AppId),
			BusinessType: order.BusinessType,
			MethodCode:   order.MethodCode,
			CountryCode:  order.CountryCode,
			Currency:     order.Currency,
			Amount:       order.ApplyAmount.String(),
			Mcc:          mcc,
			GroupIds:     groupIDs,
			AgentChain:   agentChain,
		})
		if err != nil {
			return status.Errorf(codes.Unavailable, "select payout dispatch route: %v", err)
		}
		if routeResp == nil || len(routeResp.Candidates) == 0 {
			// 尚未调用上游任何渠道，路由为空可安全判失败并解冻
			_, _, transErr := applyPayoutTransition(ctx, svcCtx, order, payoutTransitionInput{
				TraceID:        traceID,
				EventType:      statemachine.EventUpstreamSubmit,
				OperatorType:   1,
				StandardStatus: "FINAL_FAIL",
				StdErrorCode:   "NO_AVAILABLE_CHANNEL",
				FailReason:     "no available payout route at dispatch",
			})
			return transErr
		}
		candidates = routeResp.Candidates
	}

	resolvedUser := resolveDispatchUserContext(ctx, svcCtx, order, userCtx)
	var lastResp *chpb.CreatePayoutResp
	var lastErr error
	var routeTrace []map[string]any

	for idx, cand := range candidates {
		previous := *order
		next := previous
		if idx > 0 || order.ChannelCode != cand.ChannelCode || order.AccountCode != cand.AccountCode {
			next.ChannelCode = cand.ChannelCode
			next.AccountCode = cand.AccountCode
			next.ChannelProductId = int64(cand.ProductId)
			if cand.SupportPartialAutoRefund {
				next.PartialRefundMode = int64(statemachine.PartialRefundModeAuto)
			} else {
				next.PartialRefundMode = int64(statemachine.PartialRefundModeManual)
			}
			// 切换备通道时同步重算新通道上游成本与平台毛利（不改写已冻结的商户应扣额，保持资金守恒）
			if svcCtx.ChannelRpc != nil {
				if costResp, cErr := svcCtx.ChannelRpc.EstimateChannelCost(ctx, &chpb.EstimateChannelCostReq{
					ChannelCode:      cand.ChannelCode,
					ChannelAccountId: cand.ChannelAccountId,
					ChannelProductId: cand.ProductId,
					BizType:          2,
					FeeScene:         1,
					IsCommercial:     -1,
					Currency:         order.Currency,
					Amount:           order.PayeeReceiveAmount.String(),
				}); cErr == nil && costResp != nil && costResp.Matched {
					if parsedCost, pErr := money.Parse(costResp.FeeAmount); pErr == nil {
						next.ChannelCostFee = money.RoundAmount(parsedCost)
						next.PlatformProfit = money.RoundAmount(order.MerchantFee.Sub(next.ChannelCostFee).Sub(order.AgentCommission).Add(order.ChannelRebate))
					}
				}
			}
		}

		// 扣款指令发出前先提交尝试通道。恢复任务只能查这个通道，只有收到明确拒绝的调用者才能继续切备。
		next.Status = int64(statemachine.OrderStatusProcessing)
		var result sql.Result
		var claimErr error
		if idx == 0 {
			result, claimErr = svcCtx.DB.ExecCtx(ctx, `UPDATE t_payout_order SET status=?, dispatch_ready=0,
    channel_code=?, account_code=?, channel_product_id=?, partial_refund_mode=?, channel_cost_fee=?, platform_profit=?
    WHERE id=? AND status=? AND dispatch_ready=1 AND freeze_no<>''`,
				next.Status, next.ChannelCode, next.AccountCode, next.ChannelProductId, next.PartialRefundMode,
				next.ChannelCostFee, next.PlatformProfit, next.Id, statemachine.OrderStatusQueued)
		} else {
			result, claimErr = svcCtx.DB.ExecCtx(ctx, `UPDATE t_payout_order SET channel_code=?, account_code=?,
    channel_product_id=?, partial_refund_mode=?, channel_cost_fee=?, platform_profit=?
    WHERE id=? AND status=? AND channel_code=? AND account_code=? AND channel_order_no=''`,
				next.ChannelCode, next.AccountCode, next.ChannelProductId, next.PartialRefundMode, next.ChannelCostFee,
				next.PlatformProfit, next.Id, statemachine.OrderStatusProcessing, previous.ChannelCode, previous.AccountCode)
		}
		if claimErr != nil {
			return status.Errorf(codes.Unavailable, "claim payout dispatch: %v", claimErr)
		}
		won, err := result.RowsAffected()
		if err != nil {
			return status.Errorf(codes.Unavailable, "check payout dispatch claim: %v", err)
		}
		if won != 1 {
			latest, err := svcCtx.OrderModel.FindOneByOrderNoFresh(ctx, order.OrderNo)
			if err != nil {
				return status.Errorf(codes.Unavailable, "reload claimed payout order: %v", err)
			}
			*order = *latest
			return nil
		}
		*order = next
		_ = svcCtx.OrderModel.EvictCache(ctx, order)

		// 安全红线：严禁将商户 notify_url 透传给上游通道，NotifyUrl 留空由 channel-rpc 自动注入平台 https://{callback_domain}/webhook/{token}
		chResp, callErr := svcCtx.ChannelRpc.CreatePayout(ctx, &chpb.CreatePayoutReq{
			TraceId:     traceID,
			OrderNo:     order.OrderNo,
			MerchantId:  uint64(order.MerchantId),
			ChannelCode: cand.ChannelCode,
			AccountCode: cand.AccountCode,
			MethodCode:  order.MethodCode,
			CountryCode: order.CountryCode,
			Currency:    order.Currency,
			MinorUnit:   cand.MinorUnit,
			Amount:      order.PayeeReceiveAmount.String(),
			BankCode:        order.BankCode,
			AccountNo:       firstNonEmpty(resolvedUser.RawAccountNo, order.PayeeAccount),
			AccountName:     order.PayeeName,
			NotifyUrl:       "",
			T1UnixMs:        t1UnixMs,
			ProductId:       cand.ProductId,
			ProductCode:     cand.ProductCode,
			PayeeType:       order.PayeeType,
			BankName:        order.BankName,
			BankBranch:      order.BankBranch,
			SwiftBic:        order.SwiftBic,
			RoutingNo:       order.RoutingNo,
			PayeePhone:      firstNonEmpty(resolvedUser.Profile.Phone, order.PayeePhone),
			PayeeEmail:      firstNonEmpty(resolvedUser.Profile.Email, order.PayeeEmail),
			ExtraJson:       firstNonEmpty(resolvedUser.RawExtraJSON, order.ExtraParam),
			PlatformUserNo:  resolvedUser.PlatformUserNo,
			MerchantUserId:  resolvedUser.MemberID,
			PayeeFirstName:  resolvedUser.Profile.FirstName,
			PayeeLastName:   resolvedUser.Profile.LastName,
			PayeeState:      resolvedUser.Profile.State,
			PayeeCity:       resolvedUser.Profile.City,
			PayeeStreet1:    resolvedUser.Profile.Street1,
			PayeePostalCode: resolvedUser.Profile.PostalCode,
			PayeeBirthday:   resolvedUser.Profile.Birthday,
		})
		lastResp = chResp
		lastErr = callErr

		if callErr != nil || chResp == nil {
			if callErr == nil {
				callErr = errors.New("empty channel payout result")
				lastErr = callErr
			}
			routeTrace = append(routeTrace, map[string]any{
				"channel_code": cand.ChannelCode, "account_code": cand.AccountCode, "error": callErr.Error(),
			})
			// 资金安全铁律：RPC 传输/超时错误属于不确定态，立即停止并保持 PROCESSING，绝不切通道防双付、绝不解冻！
			break
		}

		routeTrace = append(routeTrace, map[string]any{
			"channel_code":    cand.ChannelCode,
			"account_code":    cand.AccountCode,
			"standard_status": chResp.StandardStatus,
			"is_final_fail":   chResp.IsFinalFail,
			"allow_failover":  chResp.AllowFailover,
			"std_code":        chResp.StdCode,
		})

		std := strings.ToUpper(strings.TrimSpace(chResp.StandardStatus))
		if std == "PENDING" || std == "PROCESSING" || std == "SUCCESS" || std == "PARTIAL_SUCCESS" {
			targetStd := chResp.StandardStatus
			if chResp.Unclaimed && (std == "PENDING" || std == "PROCESSING") {
				targetStd = "UNCLAIMED"
			}
			succAmt := strings.TrimSpace(chResp.SuccessAmount)
			if succAmt == "" && std == "SUCCESS" {
				if order.PayeeReceiveAmount.IsPositive() {
					succAmt = order.PayeeReceiveAmount.String()
				} else {
					succAmt = order.ApplyAmount.String()
				}
			}
			_, _, err := applyPayoutTransition(ctx, svcCtx, order, payoutTransitionInput{
				TraceID:        traceID,
				EventType:      statemachine.EventUpstreamSubmit,
				OperatorType:   1,
				ChannelOrderNo: chResp.ChannelOrderNo,
				StandardStatus: targetStd,
				SuccessAmount:  succAmt,
				ChannelLogID:   chResp.ChannelLogId,
				IsUnclaimed:    chResp.Unclaimed,
				DrawToken:      chResp.ClaimToken,
				DrawURL:        chResp.ClaimUrl,
				StdErrorCode:   chResp.StdCode,
				RawErrorCode:   chResp.RawCode,
				FailReason:     chResp.RawMessage,
			})
			return err
		}

		// 仅当上游明确终态失败且允许级联切备通道、且未超出策略上限时，才尝试下一个候选
		if std == "FINAL_FAIL" && chResp.IsFinalFail && chResp.AllowFailover && cand.AllowFailover && idx+1 < len(candidates) {
			if cand.MaxFailoverRetries > 0 && idx >= int(cand.MaxFailoverRetries) {
				break
			}
			continue
		}
		break
	}

	routeJSON, _ := json.Marshal(routeTrace)

	// 情况 1：网络/RPC 超时或非明确 FINAL_FAIL -> 推进到 PROCESSING(3) 挂起待查单，严禁解冻！
	if lastErr != nil || lastResp == nil || strings.ToUpper(strings.TrimSpace(lastResp.StandardStatus)) != "FINAL_FAIL" || !lastResp.IsFinalFail {
		reason := "upstream returned UNKNOWN; funds remain frozen pending query"
		rawCode, stdCode := "", "UPSTREAM_UNKNOWN"
		var chLogID uint64
		var chOrderNo string
		if lastErr != nil {
			reason = lastErr.Error()
		} else if lastResp != nil {
			reason = firstNonEmpty(lastResp.RawMessage, reason)
			rawCode = lastResp.RawCode
			stdCode = firstNonEmpty(lastResp.StdCode, stdCode)
			chLogID = lastResp.ChannelLogId
			chOrderNo = lastResp.ChannelOrderNo
		}
		// 保持已提交的 PROCESSING 状态，等待回调或查单确认。
		_, _, _ = applyPayoutTransition(ctx, svcCtx, order, payoutTransitionInput{
			TraceID:        traceID,
			EventType:      statemachine.EventUpstreamSubmit,
			OperatorType:   1,
			ChannelOrderNo: chOrderNo,
			StandardStatus: "PENDING",
			ChannelLogID:   chLogID,
			StdErrorCode:   stdCode,
			RawErrorCode:   rawCode,
			FailReason:     reason,
		})
		return nil
	}

	// 情况 2：上游明确终态拒绝（FINAL_FAIL + IsFinalFail=true）-> 推进 FAILED(6) 并安全解冻退回
	_, _, transErr := applyPayoutTransition(ctx, svcCtx, order, payoutTransitionInput{
		TraceID:        traceID,
		EventType:      statemachine.EventUpstreamSubmit,
		OperatorType:   1,
		ChannelOrderNo: lastResp.ChannelOrderNo,
		StandardStatus: "FINAL_FAIL",
		ChannelLogID:   lastResp.ChannelLogId,
		StdErrorCode:   firstNonEmpty(lastResp.StdCode, "CHANNEL_REJECTED"),
		RawErrorCode:   lastResp.RawCode,
		FailReason:     firstNonEmpty(lastResp.RawMessage, "upstream rejected payout"),
	})
	recordCreateFail(ctx, svcCtx, &model.TPayoutCreateFail{
		MerchantId:      order.MerchantId,
		MerchantNo:      order.MerchantNo,
		MerchantOrderNo: order.MerchantOrderNo,
		OrderNo:         order.OrderNo,
		MethodCode:      order.MethodCode,
		Currency:        order.Currency,
		Amount:          order.ApplyAmount,
		HasValidAmount:  1,
		ChannelCode:     order.ChannelCode,
		FailStage:       int64(statemachine.FailStageUpstreamCall),
		StdErrorCode:    firstNonEmpty(lastResp.StdCode, "CHANNEL_REJECTED"),
		RawErrorCode:    lastResp.RawCode,
		FailReason:      firstNonEmpty(lastResp.RawMessage, "upstream rejected payout"),
		RouteSnapshot:   sql.NullString{String: string(routeJSON), Valid: true},
	})
	return transErr
}

// payoutTransitionInput 描述驱动代付主订单状态机推进的标准化输入。
type payoutTransitionInput struct {
	TraceID        string
	EventType      int32
	OperatorType   int32
	OperatorID     uint64
	ChannelOrderNo string
	StandardStatus string // PENDING / UNCLAIMED / SUCCESS / PARTIAL_SUCCESS / FINAL_FAIL / CANCELED / UNKNOWN
	SuccessAmount  string // PARTIAL_SUCCESS 时必填且需满足 0 < success < apply
	ChannelLogID   uint64
	IsUnclaimed    bool
	IsConfirm      bool
	DrawToken      string
	DrawURL        string
	StdErrorCode   string
	RawErrorCode   string
	FailReason     string
}

// applyPayoutTransition 统一执行代付状态机 CAS 推进、账务结算/解冻（ledger_rpc.SettlePayout）、
// 部分成功人工退回任务生成（t_payout_partial_refund）、轨迹落库、Outbox 发布与商户异步回调。
// 资金安全铁律：
//   - UNKNOWN 绝不触发解冻或推进终态；
//   - 若终态状态已更新但账务结算上次异常（ledger_journal_no 为空），重推回调自动幂等补齐结算。
func applyPayoutTransition(ctx context.Context, svcCtx *svc.ServiceContext, order *model.TPayoutOrder, in payoutTransitionInput) (bool, int32, error) {
	targetStatus, actionable := statemachine.MapChannelStandardStatus(in.StandardStatus)
	if !actionable {
		appendOrderLog(ctx, svcCtx, &model.TPayoutOrderLog{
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
			Remark:       fmt.Sprintf("upstream returned non-actionable status %q, keep frozen", in.StandardStatus),
		})
		return false, int32(order.Status), nil
	}

	fromStatus := int32(order.Status)
	transitioned := false

	// 预先计算部分成功拆分（若金额不守恒直接报错拒收）
	var partialSplit statemachine.PartialSplit
	if targetStatus == statemachine.OrderStatusPartialSuccess {
		succAmt, err := money.Parse(strings.TrimSpace(in.SuccessAmount))
		if err != nil {
			return false, fromStatus, status.Errorf(codes.InvalidArgument, "invalid partial success_amount %q: %v", in.SuccessAmount, err)
		}
		partialSplit, err = statemachine.ComputePartialSplit(
			int32(order.DeductMode), order.ApplyAmount, order.MerchantFee, order.ActualDeductAmount, succAmt,
		)
		if err != nil {
			return false, fromStatus, status.Error(codes.InvalidArgument, err.Error())
		}
	}

	if statemachine.CanTransition(fromStatus, targetStatus) {
		updated := *order
		updated.Status = int64(targetStatus)
		if chNo := strings.TrimSpace(in.ChannelOrderNo); chNo != "" {
			updated.ChannelOrderNo = chNo
		}
		if in.IsUnclaimed {
			updated.IsUnclaimed = 1
		}
		if in.DrawToken != "" {
			updated.DrawToken = in.DrawToken
		}
		if in.DrawURL != "" {
			updated.DrawUrl = in.DrawURL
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

		now := time.Now().UTC()
		// 从待领取（UNCLAIMED）进入处理中或成功终态，或收到上游二次确认（IsConfirm）时记录领取确认时间
		if (fromStatus == statemachine.OrderStatusUnclaimed &&
			(targetStatus == statemachine.OrderStatusProcessing || targetStatus == statemachine.OrderStatusSuccess || targetStatus == statemachine.OrderStatusPartialSuccess)) ||
			(in.IsConfirm && targetStatus != statemachine.OrderStatusUnclaimed) {
			if !updated.ClaimedAt.Valid {
				updated.ClaimedAt = sql.NullTime{Time: now, Valid: true}
			}
		}
		expectedPayeeAmt := order.PayeeReceiveAmount
		if !expectedPayeeAmt.IsPositive() {
			expectedPayeeAmt = order.ApplyAmount
		}
		switch targetStatus {
		case statemachine.OrderStatusSuccess:
			updated.SuccessAmount = expectedPayeeAmt
			updated.FailedAmount = decimal.Zero
			updated.PendingRefundAmount = decimal.Zero
			updated.CompletedAt = sql.NullTime{Time: now, Valid: true}
		case statemachine.OrderStatusFailed, statemachine.OrderStatusCanceled:
			updated.SuccessAmount = decimal.Zero
			updated.FailedAmount = expectedPayeeAmt
			updated.PendingRefundAmount = decimal.Zero
			updated.CompletedAt = sql.NullTime{Time: now, Valid: true}
		case statemachine.OrderStatusPartialSuccess:
			updated.SuccessAmount = partialSplit.SuccessAmount
			updated.FailedAmount = partialSplit.FailedAmount
			if updated.PartialRefundMode == int64(statemachine.PartialRefundModeAuto) {
				updated.RefundedAmount = partialSplit.RemainingToRef
				updated.PendingRefundAmount = decimal.Zero
				updated.PartialRefundStatus = int64(statemachine.PartialRefundStatusRefunded)
			} else {
				updated.PartialRefundMode = int64(statemachine.PartialRefundModeManual)
				updated.RefundedAmount = decimal.Zero
				updated.PendingRefundAmount = partialSplit.RemainingToRef
				updated.PartialRefundStatus = int64(statemachine.PartialRefundStatusPending)
			}
			updated.CompletedAt = sql.NullTime{Time: now, Valid: true}
		}

		ok, err := svcCtx.OrderModel.UpdateStatusCAS(ctx, &updated, int64(fromStatus))
		if err != nil {
			return false, fromStatus, status.Errorf(codes.Internal, "update payout order status cas: %v", err)
		}
		if !ok {
			latest, findErr := svcCtx.OrderModel.FindOneByOrderNo(ctx, order.OrderNo)
			if findErr != nil {
				return false, fromStatus, status.Errorf(codes.Internal, "reload payout order after cas miss: %v", findErr)
			}
			*order = *latest
		} else {
			*order = updated
			transitioned = true
			appendOrderLog(ctx, svcCtx, &model.TPayoutOrderLog{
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
	} else if !statemachine.IsOrderTerminal(fromStatus) && (in.IsConfirm || strings.TrimSpace(in.DrawToken) != "" || strings.TrimSpace(in.DrawURL) != "" || (strings.TrimSpace(in.ChannelOrderNo) != "" && order.ChannelOrderNo == "")) {
		// 处理上游同态二次确认回调（如 PayPlus PAYOUT.ORDER.CREATE_CONFIRM）或迟补的 H5 领取链接/凭证，确保落库与轨迹完整不丢失
		metaChanged := false
		updated := *order
		if chNo := strings.TrimSpace(in.ChannelOrderNo); chNo != "" && updated.ChannelOrderNo == "" {
			updated.ChannelOrderNo = chNo
			metaChanged = true
		}
		if tok := strings.TrimSpace(in.DrawToken); tok != "" && updated.DrawToken != tok {
			updated.DrawToken = tok
			metaChanged = true
		}
		if u := strings.TrimSpace(in.DrawURL); u != "" && updated.DrawUrl != u {
			updated.DrawUrl = u
			metaChanged = true
		}
		if in.IsUnclaimed && updated.IsUnclaimed == 0 {
			updated.IsUnclaimed = 1
			metaChanged = true
		}
		if in.IsConfirm && !updated.ClaimedAt.Valid {
			updated.ClaimedAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
			metaChanged = true
		}
		if metaChanged {
			if ok, uErr := svcCtx.OrderModel.UpdateStatusCAS(ctx, &updated, int64(fromStatus)); uErr == nil && ok {
				*order = updated
			}
		}
		if in.IsConfirm {
			appendOrderLog(ctx, svcCtx, &model.TPayoutOrderLog{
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
				ResultCode:   "CREATE_CONFIRM",
				Remark:       firstNonEmpty(in.FailReason, "upstream payout create_confirm received (claim_token="+updated.DrawToken+")"),
			})
		}
	}

	// 终态必须确保账务结算（ledger_rpc.SettlePayout）强幂等完成；若失败必须返回错误触发重推！
	curStatus := int32(order.Status)
	if statemachine.IsOrderTerminal(curStatus) && order.FreezeNo != "" && order.LedgerJournalNo == "" {
		var settleReq *ledgerpb.SettlePayoutReq
		switch curStatus {
		case statemachine.OrderStatusSuccess:
			settleReq = &ledgerpb.SettlePayoutReq{
				IdempotencyKey: "PAYOUT_SETTLE:" + order.OrderNo,
				OrderNo:        order.OrderNo,
				MerchantId:     uint64(order.MerchantId),
				Currency:       order.Currency,
				Outcome:        "SUCCESS",
				DeductAmount:   order.ActualDeductAmount.String(),
				UnfreezeAmount: "0",
				MerchantFee:    order.MerchantFee.String(),
				SubSeq:         1,
				TraceId:        in.TraceID,
			}
		case statemachine.OrderStatusFailed, statemachine.OrderStatusCanceled:
			settleReq = &ledgerpb.SettlePayoutReq{
				IdempotencyKey: "PAYOUT_UNFREEZE:" + order.OrderNo,
				OrderNo:        order.OrderNo,
				MerchantId:     uint64(order.MerchantId),
				Currency:       order.Currency,
				Outcome:        "FINAL_FAIL",
				DeductAmount:   "0",
				UnfreezeAmount: order.ActualDeductAmount.String(),
				MerchantFee:    "0",
				SubSeq:         1,
				TraceId:        in.TraceID,
			}
		case statemachine.OrderStatusPartialSuccess:
			ps, psErr := statemachine.ComputePartialSplit(
				int32(order.DeductMode), order.ApplyAmount, order.MerchantFee, order.ActualDeductAmount, order.SuccessAmount,
			)
			if psErr != nil {
				return transitioned, curStatus, status.Error(codes.Internal, psErr.Error())
			}
			autoUnfreeze := decimal.Zero
			if order.PartialRefundMode == int64(statemachine.PartialRefundModeAuto) {
				autoUnfreeze = ps.RemainingToRef
			}
			settleReq = &ledgerpb.SettlePayoutReq{
				IdempotencyKey: "PAYOUT_PARTIAL_1:" + order.OrderNo,
				OrderNo:        order.OrderNo,
				MerchantId:     uint64(order.MerchantId),
				Currency:       order.Currency,
				Outcome:        "PARTIAL_SUCCESS",
				DeductAmount:   ps.DeductAmount.String(),
				UnfreezeAmount: autoUnfreeze.String(),
				MerchantFee:    order.MerchantFee.String(),
				SubSeq:         1,
				TraceId:        in.TraceID,
			}
		}

		if settleReq != nil && svcCtx.LedgerRpc != nil {
			sResp, err := svcCtx.LedgerRpc.SettlePayout(ctx, settleReq)
			if err != nil {
				return transitioned, curStatus, status.Errorf(codes.Unavailable, "ledger SettlePayout failed (retry required): %v", err)
			}
			order.LedgerJournalNo = sResp.JournalNo
			_ = svcCtx.OrderModel.Update(ctx, order)
		}

		// 若为人工退回模式的部分成功，自动生成 t_payout_partial_refund 待处理工单供运营审批退回
		if curStatus == statemachine.OrderStatusPartialSuccess && order.PendingRefundAmount.IsPositive() {
			prNo := svcCtx.IDGen.Next("PR")
			idemKey := "PARTIAL_REFUND:" + order.OrderNo
			if _, err := svcCtx.PartialRefundModel.Insert(ctx, &model.TPayoutPartialRefund{
				RefundNo:                   prNo,
				IdempotentKey:              idemKey,
				OrderNo:                    order.OrderNo,
				MerchantId:                 order.MerchantId,
				MerchantNo:                 order.MerchantNo,
				MerchantOrderNo:            order.MerchantOrderNo,
				ChannelCode:                order.ChannelCode,
				Currency:                   order.Currency,
				ApplyAmount:                order.ApplyAmount,
				SuccessAmount:              order.SuccessAmount,
				FailedAmount:               order.FailedAmount,
				RefundAmount:               order.PendingRefundAmount,
				HandleMode:                 int64(statemachine.PartialRefundModeManual),
				ChannelAutoRefundSupported: 0,
				UpstreamRefundStatus:       1, // 1: 等待上游退回核实
				Status:                     int64(statemachine.PartialRefundStatusPending),
				OperatorType:               1,
			}); err != nil {
				logx.WithContext(ctx).Infof("insert t_payout_partial_refund skipped or failed order_no=%s: %v", order.OrderNo, err)
			}
		}
	}

	// 终态发布 Outbox 事件并通知商户异步回调
	if statemachine.IsOrderTerminal(curStatus) {
		eventType, topic := "PAYOUT_SUCCESS", "trade.payout.succeeded"
		switch curStatus {
		case statemachine.OrderStatusPartialSuccess:
			eventType, topic = "PAYOUT_PARTIAL", "trade.payout.partial"
		case statemachine.OrderStatusFailed, statemachine.OrderStatusCanceled:
			eventType, topic = "PAYOUT_FAIL", "trade.payout.failed"
		}
		if transitioned {
			writePayoutOutbox(ctx, svcCtx, topic, order.OrderNo, map[string]any{
				"order_no":              order.OrderNo,
				"merchant_id":           order.MerchantId,
				"merchant_no":           order.MerchantNo,
				"app_id":                order.AppId,
				"merchant_order_no":     order.MerchantOrderNo,
				"channel_code":          order.ChannelCode,
				"account_code":          order.AccountCode,
				"channel_product_id":    order.ChannelProductId,
				"method_code":           order.MethodCode,
				"country_code":          order.CountryCode,
				"currency":              order.Currency,
				"apply_amount":          order.ApplyAmount.String(),
				"success_amount":        order.SuccessAmount.String(),
				"failed_amount":         order.FailedAmount.String(),
				"merchant_fee":          order.MerchantFee.String(),
				"channel_cost_fee":      order.ChannelCostFee.String(),
				"agent_commission":      order.AgentCommission.String(),
				"channel_rebate":        order.ChannelRebate.String(),
				"platform_profit":       order.PlatformProfit.String(),
				"status":                statemachine.OrderStatusName(curStatus),
				"std_error_code":        order.StdErrorCode,
				"ledger_journal_no":     order.LedgerJournalNo,
				"pending_refund_amount": order.PendingRefundAmount.String(),
				"trace_id":              in.TraceID,
				"occurred_at":           time.Now().UTC().Format(time.RFC3339Nano),
			})
		}
		if int32(order.NotifyStatus) == statemachine.NotifyStatusNone && strings.TrimSpace(order.NotifyUrl) != "" && svcCtx.NotifyRpc != nil {
			enqueueMerchantPayoutNotify(ctx, svcCtx, order, eventType, in.TraceID)
		}
		if strings.TrimSpace(order.BatchNo) != "" {
			refreshPayoutBatchProgress(ctx, svcCtx, order.BatchNo)
		}
	}

	return transitioned, curStatus, nil
}

// enqueueMerchantPayoutNotify 构造标准化商户代付回调报文并交由 notify-rpc 签名投递与阶梯重试。
func enqueueMerchantPayoutNotify(ctx context.Context, svcCtx *svc.ServiceContext, order *model.TPayoutOrder, eventType, traceID string) {
	completedAt := ""
	if order.CompletedAt.Valid {
		completedAt = order.CompletedAt.Time.UTC().Format(time.RFC3339)
	}
	payload, _ := json.Marshal(map[string]any{
		"event_type":            eventType,
		"order_no":              order.OrderNo,
		"merchant_no":           order.MerchantNo,
		"merchant_order_no":     order.MerchantOrderNo,
		"method_code":           order.MethodCode,
		"country_code":          order.CountryCode,
		"currency":              order.Currency,
		"apply_amount":          order.ApplyAmount.String(),
		"success_amount":        order.SuccessAmount.String(),
		"failed_amount":         order.FailedAmount.String(),
		"merchant_fee":          order.MerchantFee.String(),
		"actual_deduct_amount":  order.ActualDeductAmount.String(),
		"payee_receive_amount":  order.PayeeReceiveAmount.String(),
		"status":                statemachine.OrderStatusName(int32(order.Status)),
		"std_error_code":        order.StdErrorCode,
		"fail_reason":           order.FailReason,
		"extra_param":           order.ExtraParam,
		"completed_at":          completedAt,
	})
	resp, err := svcCtx.NotifyRpc.EnqueueWebhook(ctx, &notifypb.EnqueueWebhookReq{
		TraceId:         traceID,
		BizType:         2, // 2: 代付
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
		logx.WithContext(ctx).Errorf("enqueue merchant payout notify failed order_no=%s: %v", order.OrderNo, err)
		return
	}
	if changed, err := svcCtx.OrderModel.SetNotifyStatus(ctx, order, statemachine.NotifyStatusSending); err == nil && changed {
	order.NotifyStatus = int64(statemachine.NotifyStatusSending)
	}
	appendOrderLog(ctx, svcCtx, &model.TPayoutOrderLog{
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
		Remark:       "enqueued merchant payout webhook " + resp.NotifyNo,
	})
}
