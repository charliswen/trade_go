package logic

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/governor"
	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/pkg/outbox"
)

// normalizedUpstreamErr 汇总经 t_channel_error_mapping 归一后的错误码与容灾控制标志。
type normalizedUpstreamErr struct {
	StdCode       string
	ErrorCategory int32
	IsFinalFail   bool
	AllowFailover bool
	I18nKey       string
	Matched       bool
}

// normalizeUpstreamError 按通道与业务类型查询 t_channel_error_mapping（自动兼容 biz_type=3 通用映射），
// 输出标准错误码、归因分类、是否明确终态失败与是否允许级联切换备通道。
// 资金安全铁律：若为代付（bizType=2）且映射明确标注 is_final_fail=0，强制将 FINAL_FAIL 降级为 UNKNOWN，严禁误退资金。
func normalizeUpstreamError(
	ctx context.Context,
	svcCtx *svc.ServiceContext,
	channelCode string,
	bizType int64,
	rawCode string,
	currentStatus adapter.StandardStatus,
	adapterErr *adapter.NormalizedError,
) (adapter.StandardStatus, normalizedUpstreamErr) {
	res := normalizedUpstreamErr{
		StdCode:     string(currentStatus),
		IsFinalFail: currentStatus == adapter.StatusFinalFail,
	}
	if adapterErr != nil {
		if adapterErr.StdCode != "" {
			res.StdCode = adapterErr.StdCode
		}
		res.ErrorCategory = mapAdapterErrCategory(adapterErr.Category)
		res.IsFinalFail = adapterErr.IsFinalFail
		res.AllowFailover = adapterErr.AllowFailover
	}

	code := strings.TrimSpace(rawCode)
	if code == "" || svcCtx == nil || svcCtx.ConfigCache == nil || strings.TrimSpace(channelCode) == "" {
		return currentStatus, res
	}
	mappings, err := svcCtx.ConfigCache.GetErrorMappings(ctx, channelCode, bizType)
	if err != nil || len(mappings) == 0 {
		return currentStatus, res
	}
	m, ok := mappings[code]
	if !ok {
		return currentStatus, res
	}

	res.Matched = true
	if m.StdCode != "" {
		res.StdCode = m.StdCode
	}
	res.ErrorCategory = int32(m.ErrorCategory)
	res.IsFinalFail = m.IsFinalFail == 1
	res.AllowFailover = m.AllowFailover == 1
	res.I18nKey = m.I18nKey

	// 资金安全护栏：映射明确指示非终态失败（如疑似超时/上游状态不确定）时，绝不可对外宣称 FINAL_FAIL
	if !res.IsFinalFail && currentStatus == adapter.StatusFinalFail {
		currentStatus = adapter.StatusUnknown
	}
	return currentStatus, res
}

func mapAdapterErrCategory(cat adapter.ErrorCategory) int32 {
	switch cat {
	case adapter.ErrCategoryUser:
		return 1
	case adapter.ErrCategoryRisk:
		return 2
	case adapter.ErrCategoryChannel, adapter.ErrCategoryAuth:
		return 3
	case adapter.ErrCategoryParam:
		return 4
	default:
		return 0
	}
}

// resolveUpstreamBankCode 通过 t_channel_bank 二级缓存将平台标准银行码自动映射为上游渠道银行码；
// 若未配置专属映射则返回原始 bankCode 透传给适配器。
func resolveUpstreamBankCode(ctx context.Context, svcCtx *svc.ServiceContext, channelCode, countryCode, bankCode string) string {
	orig := strings.TrimSpace(bankCode)
	if orig == "" || svcCtx == nil || svcCtx.ConfigCache == nil {
		return orig
	}
	ch := strings.TrimSpace(channelCode)
	country := strings.ToUpper(strings.TrimSpace(countryCode))
	if ch == "" || country == "" {
		return orig
	}
	mappings, err := svcCtx.ConfigCache.GetBankMappings(ctx, ch, country)
	if err != nil || len(mappings) == 0 {
		return orig
	}
	if mapped, ok := mappings[orig]; ok && strings.TrimSpace(mapped) != "" {
		return strings.TrimSpace(mapped)
	}
	if mapped, ok := mappings[strings.ToUpper(orig)]; ok && strings.TrimSpace(mapped) != "" {
		return strings.TrimSpace(mapped)
	}
	return orig
}

// isChannelCallHealthy 判断一次上游通道调用是否视为通道健康（不计入熔断失败）。
// 用户/风控/参数类拒付属于业务正常拒付，不应触发通道熔断；仅通道通信超时、UNKNOWN 或通道级异常计为失败。
func isChannelCallHealthy(callErr error, status adapter.StandardStatus, normErr normalizedUpstreamErr) bool {
	if callErr != nil || status == adapter.StatusUnknown {
		return false
	}
	if status == adapter.StatusFinalFail && normErr.ErrorCategory == 3 {
		return false
	}
	return true
}

// recordCircuitOutcome 上报通道调用结果至滑动窗口熔断器；发生状态迁移时自动落库审计日志并发送 Outbox 运维告警。
func recordCircuitOutcome(
	ctx context.Context,
	logger logx.Logger,
	svcCtx *svc.ServiceContext,
	bizType int64,
	channelCode, accountCode, methodCode, currency string,
	healthy bool,
	latencyMs int64,
) {
	if svcCtx == nil || svcCtx.CircuitBreaker == nil || svcCtx.ConfigCache == nil {
		return
	}
	chCode := strings.TrimSpace(channelCode)
	var accountID int64
	if strings.TrimSpace(accountCode) != "" && svcCtx.AccountModel != nil {
		if acc, err := svcCtx.AccountModel.FindOneByAccountCode(ctx, strings.TrimSpace(accountCode)); err == nil && acc != nil {
			accountID = acc.Id
			if chCode == "" {
				chCode = acc.ChannelCode
			}
		}
	}
	if chCode == "" {
		return
	}

	specs, err := loadCircuitSpecs(ctx, svcCtx.ConfigCache, bizType)
	if err != nil {
		if logger != nil {
			logger.Errorf("load circuit rules for %s: %v", chCode, err)
		}
		// 配置暂时不可用时仍上报结果，避免半开名额耗尽后无法收敛。
	}
	tr := svcCtx.CircuitBreaker.RecordOutcomeForDimensions(bizType, chCode, accountID, methodCode, currency, healthy, latencyMs, specs)
	recordCircuitTransition(ctx, logger, svcCtx, accountCode, tr)
}

func circuitAuditAction(state governor.CircuitState) string {
	switch state {
	case governor.CircuitHalfOpen:
		return "CIRCUIT_HALF_OPEN"
	case governor.CircuitClosed:
		return "CIRCUIT_RECOVER"
	default:
		return "CIRCUIT_OPEN"
	}
}

func circuitAuditData(tr governor.CircuitTransition, accountCode string) map[string]any {
	return map[string]any{
		"biz_type": tr.BizType, "channel_code": tr.ChannelCode, "channel_account_id": tr.AccountID,
		"account_code": accountCode, "method_code": tr.MethodCode, "currency": tr.Currency,
		"previous_state": tr.FromState, "current_state": tr.ToState,
		"target_label": strings.Join([]string{accountCode, tr.MethodCode, tr.Currency}, " / "),
		"rule_code":    tr.RuleCode, "reason": tr.Reason, "success_rate": tr.SuccessRate.String(),
		"avg_latency_ms": tr.AvgLatencyMs, "consec_fails": tr.ConsecFails, "sample_count": tr.SampleCount,
	}
}

func recordCircuitTransition(ctx context.Context, logger logx.Logger, svcCtx *svc.ServiceContext, accountCode string, tr governor.CircuitTransition) {
	if tr.EnteredHalfOpen != nil {
		recordCircuitTransition(ctx, logger, svcCtx, accountCode, *tr.EnteredHalfOpen)
	}
	if !tr.Changed {
		return
	}
	action := circuitAuditAction(tr.ToState)
	afterSnap, _ := json.Marshal(circuitAuditData(tr, accountCode))
	if svcCtx.AuditLogModel != nil {
		_, _ = svcCtx.AuditLogModel.Insert(ctx, &model.TChannelAuditLog{
			TargetType:    5, // 5: 路由/熔断/商户策略/计划
			TargetId:      tr.AccountID,
			ChannelCode:   tr.ChannelCode,
			Action:        action,
			AfterData:     nullString(string(afterSnap)),
			TriggerSource: 1, // 1: 系统自动熔断/恢复
			OperatorId:    0,
			Reason:        tr.Reason,
		})
	}
	if tr.NotifyEnabled && svcCtx.DB != nil && svcCtx.IDGen != nil {
		eventID := svcCtx.IDGen.Next("EV")
		if oErr := outbox.InsertSessionTx(ctx, svcCtx.DB, eventID, "trade.channel.circuit_changed", tr.ChannelCode, map[string]any{
			"action":         action,
			"biz_type":       tr.BizType,
			"channel_code":   tr.ChannelCode,
			"account_id":     tr.AccountID,
			"account_code":   accountCode,
			"method_code":    tr.MethodCode,
			"currency":       tr.Currency,
			"rule_code":      tr.RuleCode,
			"from_state":     string(tr.FromState),
			"to_state":       string(tr.ToState),
			"reason":         tr.Reason,
			"success_rate":   tr.SuccessRate.String(),
			"avg_latency_ms": tr.AvgLatencyMs,
			"consec_fails":   tr.ConsecFails,
			"sample_count":   tr.SampleCount,
		}); oErr != nil && logger != nil {
			logger.Errorf("insert circuit outbox event failed: channel=%s err=%v", tr.ChannelCode, oErr)
		}
	}
}

// recordAcceptedQuotaUsage 在通道受理（PENDING/SUCCESS/PARTIAL_SUCCESS）后按子商户账号时区实时累加账号与产品已用限额；
// 当调用方透传了路由命中的 productID / productCode 时，严格按精确产品 ID 累加，避免同方式多限额档位重叠时记错产品额度。
func recordAcceptedQuotaUsage(
	ctx context.Context,
	logger logx.Logger,
	svcCtx *svc.ServiceContext,
	accountCode string,
	bizType int64,
	methodCode, countryCode, currency string,
	productID uint64,
	productCode string,
	status adapter.StandardStatus,
	amount decimal.Decimal,
) {
	if svcCtx == nil || svcCtx.QuotaTracker == nil || svcCtx.AccountModel == nil {
		return
	}
	if !amount.IsPositive() {
		return
	}
	// 明确终态失败的请求不消耗渠道日/月成功额度
	if status != adapter.StatusPending && status != adapter.StatusSuccess && status != adapter.StatusPartialSuccess {
		return
	}
	accCode := strings.TrimSpace(accountCode)
	if accCode == "" {
		return
	}
	acc, err := svcCtx.AccountModel.FindOneByAccountCode(ctx, accCode)
	if err != nil || acc == nil {
		return
	}
	if acc.DailyLimit.IsPositive() || acc.MonthlyLimit.IsPositive() {
		if err := svcCtx.QuotaTracker.RecordUsage(ctx, governor.QuotaScopeAccount, acc.Id, acc.LimitTimezone, amount); err != nil && logger != nil {
			logger.Errorf("record channel account quota usage failed: account=%s err=%v", accCode, err)
		}
	}

	// 优先按路由选中的精确产品 ID / 编码累加产品日限额，防止同方式多档位区间重叠导致误记
	var exactProd *model.TChannelProduct
	if svcCtx.ProductModel != nil {
		if productID > 0 {
			if p, pErr := svcCtx.ProductModel.FindOne(ctx, int64(productID)); pErr == nil && p != nil {
				exactProd = p
			}
		} else if pc := strings.TrimSpace(productCode); pc != "" {
			if p, pErr := svcCtx.ProductModel.FindOneByProductCode(ctx, pc); pErr == nil && p != nil {
				exactProd = p
			}
		}
	}
	if exactProd != nil {
		if exactProd.DailyLimit.IsPositive() {
			if err := svcCtx.QuotaTracker.RecordUsage(ctx, governor.QuotaScopeProduct, exactProd.Id, acc.LimitTimezone, amount); err != nil && logger != nil {
				logger.Errorf("record channel product quota usage failed: product=%s err=%v", exactProd.ProductCode, err)
			}
		}
		return
	}

	mCode := strings.ToUpper(strings.TrimSpace(methodCode))
	ccy := strings.ToUpper(strings.TrimSpace(currency))
	if svcCtx.ConfigCache != nil && bizType > 0 && mCode != "" && ccy != "" {
		prods, pErr := svcCtx.ConfigCache.GetChannelProducts(ctx, bizType, countryCode, ccy)
		if pErr == nil && len(prods) > 0 {
			var matched *model.TChannelProduct
			var fallback *model.TChannelProduct
			for i := range prods {
				p := &prods[i]
				if !strings.EqualFold(p.AccountCode, accCode) || !strings.EqualFold(p.MethodCode, mCode) {
					continue
				}
				if fallback == nil {
					fallback = p
				}
				minOk := !p.MinAmount.IsPositive() || amount.GreaterThanOrEqual(p.MinAmount)
				maxOk := !p.MaxAmount.IsPositive() || amount.LessThanOrEqual(p.MaxAmount)
				if minOk && maxOk {
					matched = p
					break
				}
			}
			if matched == nil {
				matched = fallback
			}
			if matched != nil && matched.DailyLimit.IsPositive() {
				if err := svcCtx.QuotaTracker.RecordUsage(ctx, governor.QuotaScopeProduct, matched.Id, acc.LimitTimezone, amount); err != nil && logger != nil {
					logger.Errorf("record channel product quota usage failed: product=%s err=%v", matched.ProductCode, err)
				}
			}
		}
	}
}

func convertCircuitRuleSpecs(rows []model.TChannelCircuitRule) []governor.CircuitRuleSpec {
	out := make([]governor.CircuitRuleSpec, 0, len(rows))
	for _, r := range rows {
		out = append(out, governor.CircuitRuleSpec{
			RuleCode:           r.RuleCode,
			RuleName:           r.RuleName,
			BizType:            r.BizType,
			ChannelCode:        r.ChannelCode,
			ChannelAccountID:   r.ChannelAccountId,
			WindowSeconds:      r.WindowSeconds,
			MinRequests:        r.MinRequests,
			MinSuccessRate:     r.MinSuccessRate,
			MaxConsecFails:     r.MaxConsecFails,
			MaxAvgLatencyMs:    r.MaxAvgLatencyMs,
			TimeoutThresholdMs: r.TimeoutThresholdMs,
			RecoverRate:        r.RecoverRate,
			TriggerMode:        r.TriggerMode,
			ActionType:         r.ActionType,
			DegradeWeight:      r.DegradeWeight,
			CooldownSeconds:    r.CooldownSeconds,
			HalfOpenProbes:     r.HalfOpenProbes,
			AutoRecover:        r.AutoRecover == 1,
			NotifyEnabled:      r.NotifyEnabled == 1,
		})
	}
	return out
}

func convertScheduleSpecs(rows []model.TChannelSchedule) []governor.ScheduleSpec {
	out := make([]governor.ScheduleSpec, 0, len(rows))
	for _, r := range rows {
		var startAt, endAt *time.Time
		if r.StartAt.Valid {
			t := r.StartAt.Time.UTC()
			startAt = &t
		}
		if r.EndAt.Valid {
			t := r.EndAt.Time.UTC()
			endAt = &t
		}
		out = append(out, governor.ScheduleSpec{
			ScheduleCode: r.ScheduleCode,
			ScheduleName: r.ScheduleName,
			ScopeType:    r.ScopeType,
			ScopeID:      r.ScopeId,
			ActionType:   r.ActionType,
			TargetWeight: r.TargetWeight,
			ScheduleType: r.ScheduleType,
			Timezone:     r.Timezone,
			Weekdays:     r.Weekdays,
			StartTime:    r.StartTime,
			EndTime:      r.EndTime,
			StartAt:      startAt,
			EndAt:        endAt,
		})
	}
	return out
}

func convertCostRuleSpecs(rows []model.TChannelCostRule) []governor.CostRuleSpec {
	out := make([]governor.CostRuleSpec, 0, len(rows))
	for _, r := range rows {
		var expAt *time.Time
		if r.ExpiredAt.Valid {
			t := r.ExpiredAt.Time.UTC()
			expAt = &t
		}
		out = append(out, governor.CostRuleSpec{
			RuleID:           r.Id,
			RuleCode:         r.RuleCode,
			ChannelProductID: r.ChannelProductId,
			ChannelAccountID: r.ChannelAccountId,
			ChannelCode:      r.ChannelCode,
			BizType:          r.BizType,
			FeeScene:         r.FeeScene,
			CardScope:        r.CardScope,
			IsCommercial:     r.IsCommercial,
			TierType:         r.TierType,
			TierMinAmount:    r.TierMinAmount,
			TierMaxAmount:    r.TierMaxAmount,
			CalcMode:         r.CalcMode,
			Rate:             r.Rate,
			FixedFee:         r.FixedFee,
			MinFee:           r.MinFee,
			MaxFee:           r.MaxFee,
			FeeCurrency:      r.FeeCurrency,
			Priority:         r.Priority,
			EffectiveAt:      r.EffectiveAt.UTC(),
			ExpiredAt:        expAt,
		})
	}
	return out
}
