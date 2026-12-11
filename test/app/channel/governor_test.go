package channel_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/app/channel/governor"
	"trade_go/app/channel/router"
)

// TestScheduleDailyCrossMidnightAndWeekly 验证每日跨午夜维护窗口、每周跨午夜昨日周几回溯、
// 一次性窗口、降权取最小值、仅窗口内生效（多窗口并集）及路由规则计划拦截。
func TestScheduleDailyCrossMidnightAndWeekly(t *testing.T) {
	// 1. 每日跨午夜维护（Asia/Jakarta UTC+7: 23:30 - 00:30）
	dailyMaint := governor.ScheduleSpec{
		ScheduleCode: "ID_BCA_NIGHTLY",
		ScopeType:    governor.ScheduleScopeAccount,
		ScopeID:      101,
		ActionType:   governor.ScheduleActionSkip,
		ScheduleType: governor.ScheduleTypeDaily,
		Timezone:     "Asia/Jakarta",
		StartTime:    "23:30",
		EndTime:      "00:30",
	}
	if err := governor.ValidateScheduleSpec(dailyMaint); err != nil {
		t.Fatalf("unexpected validation err: %v", err)
	}
	// UTC 16:45 = Jakarta 23:45 -> 命中维护窗口
	tIn1 := time.Date(2026, 6, 10, 16, 45, 0, 0, time.UTC)
	if !governor.IsInWindow(tIn1, dailyMaint) {
		t.Fatalf("expected 23:45 Jakarta to be inside 23:30-00:30 window")
	}
	// UTC 17:15 = Jakarta 00:15 -> 跨午夜仍命中维护窗口
	tIn2 := time.Date(2026, 6, 10, 17, 15, 0, 0, time.UTC)
	if !governor.IsInWindow(tIn2, dailyMaint) {
		t.Fatalf("expected 00:15 Jakarta to be inside 23:30-00:30 window")
	}
	// UTC 18:00 = Jakarta 01:00 -> 已出维护窗口
	tOut := time.Date(2026, 6, 10, 18, 0, 0, 0, time.UTC)
	if governor.IsInWindow(tOut, dailyMaint) {
		t.Fatalf("expected 01:00 Jakarta to be outside 23:30-00:30 window")
	}

	// 2. 每周跨午夜维护（仅周六=6 的 23:00 - 周日 02:00 UTC）
	weeklyMaint := governor.ScheduleSpec{
		ScheduleCode: "SAT_NIGHT",
		ScopeType:    governor.ScheduleScopeChannel,
		ScopeID:      10,
		ActionType:   governor.ScheduleActionSkip,
		ScheduleType: governor.ScheduleTypeWeekly,
		Timezone:     "UTC",
		Weekdays:     "6",
		StartTime:    "23:00",
		EndTime:      "02:00",
	}
	// 2026-06-14 是周日 01:30 UTC（前一天为周六）-> 应命中
	sunEarly := time.Date(2026, 6, 14, 1, 30, 0, 0, time.UTC)
	if !governor.IsInWindow(sunEarly, weeklyMaint) {
		t.Fatalf("expected Sunday 01:30 UTC to inherit Saturday overnight schedule")
	}
	// 2026-06-15 是周一 01:30 UTC（前一天为周日，不在 weekdays=6）-> 不应命中
	monEarly := time.Date(2026, 6, 15, 1, 30, 0, 0, time.UTC)
	if governor.IsInWindow(monEarly, weeklyMaint) {
		t.Fatalf("expected Monday 01:30 UTC not to match Saturday overnight schedule")
	}

	// 3. 候选综合评估：降权取最小权重 + 仅营业时段外自动屏蔽 + 路由规则计划拦截
	startUTC := time.Date(2026, 6, 10, 8, 0, 0, 0, time.UTC)
	endUTC := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	schedules := []governor.ScheduleSpec{
		{
			ScheduleCode: "DEG_HIGH",
			ScopeType:    governor.ScheduleScopeProduct,
			ScopeID:      501,
			ActionType:   governor.ScheduleActionDegrade,
			TargetWeight: 30,
			ScheduleType: governor.ScheduleTypeOneTime,
			StartAt:      &startUTC,
			EndAt:        &endUTC,
		},
		{
			ScheduleCode: "DEG_LOW",
			ScopeType:    governor.ScheduleScopeAccount,
			ScopeID:      101,
			ActionType:   governor.ScheduleActionDegrade,
			TargetWeight: 10,
			ScheduleType: governor.ScheduleTypeOneTime,
			StartAt:      &startUTC,
			EndAt:        &endUTC,
		},
		{
			ScheduleCode: "BIZ_HOURS",
			ScopeType:    governor.ScheduleScopeChannel,
			ScopeID:      20,
			ActionType:   governor.ScheduleActionOnlyInWindow,
			ScheduleType: governor.ScheduleTypeDaily,
			Timezone:     "UTC",
			StartTime:    "09:00",
			EndTime:      "17:00",
		},
		{
			ScheduleCode: "RULE_PAUSE",
			ScopeType:    governor.ScheduleScopeRouteRule,
			ScopeID:      900,
			ActionType:   governor.ScheduleActionSkip,
			ScheduleType: governor.ScheduleTypeOneTime,
			StartAt:      &startUTC,
			EndAt:        &endUTC,
		},
	}

	at10 := time.Date(2026, 6, 10, 10, 0, 0, 0, time.UTC)
	dec := governor.EvaluateCandidateSchedules(at10, schedules, 20, 101, 501)
	if dec.Blocked || dec.DegradeWeight == nil || *dec.DegradeWeight != 10 {
		t.Fatalf("expected non-blocked with min degrade weight 10, got %+v", dec)
	}
	if !governor.IsRouteRuleBlockedBySchedules(at10, schedules, 900) {
		t.Fatalf("expected route rule 900 to be blocked at 10:00 UTC")
	}

	// 18:00 UTC 超出 BIZ_HOURS(09:00-17:00) -> 自动 Blocked
	at18 := time.Date(2026, 6, 10, 18, 0, 0, 0, time.UTC)
	decOut := governor.EvaluateCandidateSchedules(at18, schedules, 20, 101, 501)
	if !decOut.Blocked {
		t.Fatalf("expected channel 20 to be blocked outside only-in-window business hours")
	}
}

// TestCircuitBreakerLifecycleAndHalfOpenRecovery 验证滑动窗口熔断器全生命周期：
// 连续失败秒级熔断 -> 冷却期拦截 -> 冷却到期半开限额探活 -> 探活达标自动恢复 CLOSED；
// 同时验证降权熔断模式与人工 Reset。
func TestCircuitBreakerLifecycleAndHalfOpenRecovery(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	cb := governor.NewCircuitBreaker(func() time.Time { return now })

	rules := []governor.CircuitRuleSpec{
		{
			RuleCode:         "PAYIN_CH_A",
			RuleName:         "通道A代收熔断",
			BizType:          1,
			ChannelCode:      "CH_A",
			ChannelAccountID: 101,
			WindowSeconds:    60,
			MinRequests:      5,
			MinSuccessRate:   decimal.RequireFromString("0.60"),
			MaxConsecFails:   3,
			TriggerMode:      governor.CircuitTriggerAny,
			ActionType:       governor.CircuitActionOpen,
			CooldownSeconds:  30,
			HalfOpenProbes:   2,
			AutoRecover:      true,
			NotifyEnabled:    true,
		},
		{
			RuleCode:        "PAYIN_DEGRADE",
			RuleName:        "全局降权熔断",
			BizType:         1,
			ChannelCode:     "",
			WindowSeconds:   60,
			MinRequests:     2,
			MaxAvgLatencyMs: 2000,
			TriggerMode:     governor.CircuitTriggerAny,
			ActionType:      governor.CircuitActionDegrade,
			DegradeWeight:   5,
			CooldownSeconds: 60,
			HalfOpenProbes:  1,
			AutoRecover:     false,
		},
	}

	// 1. 连续 3 次通道异常触发全量熔断
	cb.RecordOutcome(1, "CH_A", 101, "CARD", "USD", false, 1200, rules)
	cb.RecordOutcome(1, "CH_A", 101, "CARD", "USD", false, 1200, rules)
	trOpen := cb.RecordOutcome(1, "CH_A", 101, "CARD", "USD", false, 1200, rules)
	if !trOpen.Changed || trOpen.ToState != governor.CircuitOpen || !trOpen.NotifyEnabled {
		t.Fatalf("expected CLOSED->OPEN on 3rd consecutive fail, got %+v", trOpen)
	}

	// 冷却期内应 Blocked=true
	dec := cb.Evaluate(1, "CH_A", 101, "CARD", "USD")
	if !dec.Blocked || dec.State != governor.CircuitOpen {
		t.Fatalf("expected OPEN blocked during cooldown, got %+v", dec)
	}

	// 2. 推进 31 秒进入 HALF_OPEN：仅放行 2 笔探活，第 3 笔并发拦截
	now = now.Add(31 * time.Second)
	p1 := cb.Evaluate(1, "CH_A", 101, "CARD", "USD")
	p2 := cb.Evaluate(1, "CH_A", 101, "CARD", "USD")
	p3 := cb.Evaluate(1, "CH_A", 101, "CARD", "USD")
	if p1.Blocked || p2.Blocked || !p3.Blocked || p1.State != governor.CircuitHalfOpen {
		t.Fatalf("expected exactly 2 half-open probes allowed, got p1=%+v p2=%+v p3=%+v", p1, p2, p3)
	}

	// 3. 2 笔探活全部成功 -> 自动恢复 CLOSED
	tr1 := cb.RecordOutcome(1, "CH_A", 101, "CARD", "USD", true, 180, rules)
	if tr1.Changed {
		t.Fatalf("should stay HALF_OPEN after 1/2 probes, got %+v", tr1)
	}
	trRec := cb.RecordOutcome(1, "CH_A", 101, "CARD", "USD", true, 160, rules)
	if !trRec.Changed || trRec.FromState != governor.CircuitHalfOpen || trRec.ToState != governor.CircuitClosed {
		t.Fatalf("expected HALF_OPEN->CLOSED after 2/2 probes, got %+v", trRec)
	}
	if decAfter := cb.Evaluate(1, "CH_A", 101, "CARD", "USD"); decAfter.Blocked || decAfter.State != governor.CircuitClosed {
		t.Fatalf("expected CLOSED after recovery, got %+v", decAfter)
	}

	// 4. 命中全局高延迟降权规则：不拦截但强制降权至 5，支持人工 Reset 恢复
	cb.RecordOutcome(1, "CH_B", 202, "CARD", "USD", true, 2500, rules)
	trDeg := cb.RecordOutcome(1, "CH_B", 202, "CARD", "USD", true, 2600, rules)
	if !trDeg.Changed || trDeg.ToState != governor.CircuitOpen {
		t.Fatalf("expected latency degrade trip, got %+v", trDeg)
	}
	decDeg := cb.Evaluate(1, "CH_B", 202, "CARD", "USD")
	if decDeg.Blocked || decDeg.DegradeWeight == nil || *decDeg.DegradeWeight != 5 {
		t.Fatalf("expected non-blocked degrade weight=5, got %+v", decDeg)
	}
	trReset := cb.Reset(1, "CH_B", 202, "CARD", "USD", "ops manual recover")
	if !trReset.Changed || trReset.ToState != governor.CircuitClosed {
		t.Fatalf("expected manual reset to CLOSED, got %+v", trReset)
	}
}

// TestQuotaTrackerTimezoneDayAndMonthLimits 验证按通道 IANA 时区自动切日/切月的日/月限额精准校验与累计。
func TestQuotaTrackerTimezoneDayAndMonthLimits(t *testing.T) {
	now := time.Date(2026, 6, 10, 14, 30, 0, 0, time.UTC) // Asia/Tokyo = 2026-06-10 23:30
	qt := governor.NewQuotaTracker(governor.NewMemoryQuotaStore(), func() time.Time { return now })
	ctx := context.Background()

	dailyLimit := decimal.RequireFromString("1000.00")
	monthlyLimit := decimal.RequireFromString("1500.00")

	if err := qt.RecordUsage(ctx, governor.QuotaScopeAccount, 88, "Asia/Tokyo", decimal.RequireFromString("800.25")); err != nil {
		t.Fatalf("RecordUsage failed: %v", err)
	}
	// 当日剩余 199.75，请求 200.00 应触发日限额拦截
	ok, reason, err := qt.CheckLimits(ctx, governor.QuotaScopeAccount, 88, "Asia/Tokyo", dailyLimit, monthlyLimit, decimal.RequireFromString("200.00"))
	if err != nil || ok || reason == "" {
		t.Fatalf("expected daily limit exceeded, got ok=%v reason=%q err=%v", ok, reason, err)
	}

	// 推进 1 小时至 UTC 15:30 = Tokyo 次日 00:30：日限额自动重置，但月限额仍累计 800.25
	now = now.Add(1 * time.Hour)
	okNextDay, _, err := qt.CheckLimits(ctx, governor.QuotaScopeAccount, 88, "Asia/Tokyo", dailyLimit, monthlyLimit, decimal.RequireFromString("600.00"))
	if err != nil || !okNextDay {
		t.Fatalf("expected Tokyo midnight rollover to reset daily limit, got ok=%v err=%v", okNextDay, err)
	}
	// 请求 800.00 虽未超次日日限额，但 800.25 + 800.00 = 1600.25 > 月限额 1500.00 -> 应拦截
	okMonth, _, err := qt.CheckLimits(ctx, governor.QuotaScopeAccount, 88, "Asia/Tokyo", dailyLimit, monthlyLimit, decimal.RequireFromString("800.00"))
	if err != nil || okMonth {
		t.Fatalf("expected monthly limit exceeded across Tokyo rollover, got ok=%v err=%v", okMonth, err)
	}
}

// TestRouteStrategiesWeightedCostAndSuccessRate 验证路由规则的加权、成本最低、成功率优先策略及降权强制权重覆写。
func TestRouteStrategiesWeightedCostAndSuccessRate(t *testing.T) {
	forcedLow := int64(1)
	pool := []router.ProductCandidate{
		{
			ProductID: 1, ProductCode: "P_A", AccountID: 11, ChannelCode: "CH_A", AccountCode: "A1",
			MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
			DefaultWeight: 100, EstimatedFee: decimal.RequireFromString("2.50"), SuccessRate: decimal.RequireFromString("0.82"),
			ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true,
		},
		{
			ProductID: 2, ProductCode: "P_B", AccountID: 12, ChannelCode: "CH_B", AccountCode: "B1",
			MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
			DefaultWeight: 50, EstimatedFee: decimal.RequireFromString("1.20"), SuccessRate: decimal.RequireFromString("0.98"),
			ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true,
		},
	}
	in := router.RouteInput{BizType: 1, MerchantID: 1, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: decimal.RequireFromString("100")}

	// 1. 成本最低优先 -> P_B (1.20 < 2.50) 排首位
	ruleCost := []router.RouteRuleSpec{{
		RuleCode: "R_COST", TargetType: 1, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
		Strategy: router.RouteStrategyLowestCost, Priority: 10,
		Targets: []router.RouteRuleTargetSpec{{ProductID: 1, Sort: 1, Weight: 100}, {ProductID: 2, Sort: 2, Weight: 50}},
	}}
	gotCost := router.EvaluateRoute(in, pool, nil, ruleCost)
	if len(gotCost) != 2 || gotCost[0].ProductCode != "P_B" {
		t.Fatalf("expected lowest cost P_B first, got %+v", gotCost)
	}

	// 2. 成功率优先 -> P_B (0.98 > 0.82) 排首位
	ruleSucc := []router.RouteRuleSpec{{
		RuleCode: "R_SUCC", TargetType: 1, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
		Strategy: router.RouteStrategySuccessRate, Priority: 10,
		Targets: []router.RouteRuleTargetSpec{{ProductID: 1, Sort: 1, Weight: 100}, {ProductID: 2, Sort: 2, Weight: 50}},
	}}
	gotSucc := router.EvaluateRoute(in, pool, nil, ruleSucc)
	if len(gotSucc) != 2 || gotSucc[0].ProductCode != "P_B" {
		t.Fatalf("expected highest success rate P_B first, got %+v", gotSucc)
	}

	// 3. 加权分流 + ForcedWeight（模拟 P_A 触发熔断/维护降权至 1）-> P_B (50 > 1) 自动跃升首位
	pool[0].ForcedWeight = &forcedLow
	ruleWeighted := []router.RouteRuleSpec{{
		RuleCode: "R_WEIGHT", TargetType: 1, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
		Strategy: router.RouteStrategyWeighted, Priority: 10,
		Targets: []router.RouteRuleTargetSpec{{ProductID: 1, Sort: 1, Weight: 100}, {ProductID: 2, Sort: 2, Weight: 50}},
	}}
	gotWeighted := router.EvaluateRoute(in, pool, nil, ruleWeighted)
	if len(gotWeighted) != 2 || gotWeighted[0].ProductCode != "P_B" || gotWeighted[1].EffectiveWeight != 1 {
		t.Fatalf("expected degraded P_A forced weight=1 behind P_B, got %+v", gotWeighted)
	}
}

// TestChannelCostCalculatorTiersFloorCapAndSpecificity 验证通道成本试算引擎：
// 混合费率（比例+固定）封底/封顶、按月累计阶梯、产品级规则覆盖通道级、渠道返佣（IsRebate）及生效时间窗过滤。
func TestChannelCostCalculatorTiersFloorCapAndSpecificity(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	expired := now.Add(-1 * time.Hour)
	future := now.Add(24 * time.Hour)

	rules := []governor.CostRuleSpec{
		{
			RuleID: 1, RuleCode: "CH_BASE", ChannelCode: "CH_A", BizType: 1, FeeScene: governor.FeeSceneSuccessTx,
			IsCommercial: -1, CalcMode: governor.CalcModeMixed,
			Rate: decimal.RequireFromString("0.025"), FixedFee: decimal.RequireFromString("0.30"),
			MinFee: decimal.RequireFromString("1.00"), MaxFee: decimal.RequireFromString("15.00"),
			Priority: 100, EffectiveAt: now.Add(-24 * time.Hour),
		},
		{
			RuleID: 2, RuleCode: "PROD_SPECIAL", ChannelCode: "CH_A", ChannelProductID: 501, BizType: 1, FeeScene: governor.FeeSceneSuccessTx,
			IsCommercial: -1, TierType: governor.TierTypeMonthVolume, TierMinAmount: decimal.RequireFromString("100000"),
			CalcMode: governor.CalcModeRateOnly, Rate: decimal.RequireFromString("0.018"),
			Priority: 50, EffectiveAt: now.Add(-24 * time.Hour),
		},
		{
			RuleID: 3, RuleCode: "EXPIRED_RULE", ChannelCode: "CH_A", ChannelProductID: 501, BizType: 1, FeeScene: governor.FeeSceneSuccessTx,
			IsCommercial: -1, CalcMode: governor.CalcModeRateOnly, Rate: decimal.RequireFromString("0.001"),
			Priority: 1, EffectiveAt: now.Add(-48 * time.Hour), ExpiredAt: &expired,
		},
		{
			RuleID: 4, RuleCode: "FUTURE_RULE", ChannelCode: "CH_A", ChannelProductID: 501, BizType: 1, FeeScene: governor.FeeSceneSuccessTx,
			IsCommercial: -1, CalcMode: governor.CalcModeRateOnly, Rate: decimal.RequireFromString("0.001"),
			Priority: 1, EffectiveAt: future,
		},
		{
			RuleID: 5, RuleCode: "CH_REBATE", ChannelCode: "CH_A", BizType: 1, FeeScene: governor.FeeSceneRebate,
			IsCommercial: -1, CalcMode: governor.CalcModeRateOnly, Rate: decimal.RequireFromString("0.003"),
			Priority: 10, EffectiveAt: now.Add(-24 * time.Hour),
		},
	}

	// 1. 小额 10.00 命中 CH_BASE：10*0.025+0.30 = 0.55，触发 MinFee=1.00 封底
	rFloor := governor.CalculateChannelCost(governor.CostCalcInput{
		ChannelCode: "CH_A", ChannelProductID: 999, BizType: 1, FeeScene: governor.FeeSceneSuccessTx,
		IsCommercial: -1, Currency: "USD", Amount: decimal.RequireFromString("10.00"), At: now,
	}, rules)
	if !rFloor.Matched || rFloor.RuleCode != "CH_BASE" || !rFloor.FeeAmount.Equal(decimal.RequireFromString("1.00")) {
		t.Fatalf("expected floor fee 1.00 from CH_BASE, got %+v", rFloor)
	}

	// 2. 大额 2000.00 命中 CH_BASE：2000*0.025+0.30 = 50.30，触发 MaxFee=15.00 封顶
	rCap := governor.CalculateChannelCost(governor.CostCalcInput{
		ChannelCode: "CH_A", ChannelProductID: 999, BizType: 1, FeeScene: governor.FeeSceneSuccessTx,
		IsCommercial: -1, Currency: "USD", Amount: decimal.RequireFromString("2000.00"), At: now,
	}, rules)
	if !rCap.Matched || !rCap.FeeAmount.Equal(decimal.RequireFromString("15.00")) {
		t.Fatalf("expected capped fee 15.00 from CH_BASE, got %+v", rCap)
	}

	// 3. 产品 501 且月交易量达 150000 -> 跳过已过期/未生效规则，命中 PROD_SPECIAL (1000 * 0.018 = 18)
	rTier := governor.CalculateChannelCost(governor.CostCalcInput{
		ChannelCode: "CH_A", ChannelProductID: 501, BizType: 1, FeeScene: governor.FeeSceneSuccessTx,
		IsCommercial: -1, Currency: "USD", Amount: decimal.RequireFromString("1000.00"),
		MonthlyVolume: decimal.RequireFromString("150000"), At: now,
	}, rules)
	if !rTier.Matched || rTier.RuleCode != "PROD_SPECIAL" || !rTier.FeeAmount.Equal(decimal.RequireFromString("18")) {
		t.Fatalf("expected PROD_SPECIAL fee 18, got %+v", rTier)
	}

	// 4. 返佣场景 FeeScene=8 -> IsRebate=true，1000 * 0.003 = 3
	rReb := governor.CalculateChannelCost(governor.CostCalcInput{
		ChannelCode: "CH_A", BizType: 1, FeeScene: governor.FeeSceneRebate,
		IsCommercial: -1, Currency: "USD", Amount: decimal.RequireFromString("1000.00"), At: now,
	}, rules)
	if !rReb.Matched || !rReb.IsRebate || !rReb.FeeAmount.Equal(decimal.RequireFromString("3")) {
		t.Fatalf("expected rebate 3 with IsRebate=true, got %+v", rReb)
	}
}

// TestCircuitFourDimensionsAndTimeout 验证相同四维共享窗口，超时边界计为失败，其他方式和币种保持独立。
func TestCircuitFourDimensionsAndTimeout(t *testing.T) {
	cb := governor.NewCircuitBreaker(nil)
	rules := []governor.CircuitRuleSpec{{
		BizType: 0, RuleCode: "DEFAULT", WindowSeconds: 300, MaxConsecFails: 2,
		TimeoutThresholdMs: 8000, CooldownSeconds: 180, AutoRecover: true,
		ActionType: governor.CircuitActionOpen,
	}}
	cb.RecordOutcome(1, " ch ", 9, " card ", " usd ", true, 8000, rules)
	tr := cb.RecordOutcome(1, "CH", 9, "CARD", "USD", true, 8001, rules)
	if !tr.Changed || tr.ToState != governor.CircuitOpen || tr.SampleCount != 2 || !strings.Contains(tr.Reason, "超时") {
		t.Fatalf("expected two timeouts to trip the shared bucket: %+v", tr)
	}
	for _, dims := range [][2]string{{"CARD", "EUR"}, {"BANK", "USD"}} {
		if got := cb.Snapshot(1, "CH", 9, dims[0], dims[1]); got.State != governor.CircuitClosed || got.SampleCount != 0 {
			t.Fatalf("unexpected state in %v: %+v", dims, got)
		}
	}
	if got := cb.Snapshot(2, "CH", 9, "CARD", "USD"); got.State != governor.CircuitClosed {
		t.Fatalf("payin state leaked into payout: %+v", got)
	}
	cb.SetState(1, "CH", 9, "BANK", "USD", governor.CircuitOpen, 180, 5, decimal.Zero, "人工熔断")
	cb.Reset(1, "CH", 9, "", "", "恢复全部")
	for _, method := range []string{"CARD", "BANK"} {
		if got := cb.Snapshot(1, "CH", 9, method, "USD"); got.State != governor.CircuitClosed || got.SampleCount != 0 {
			t.Fatalf("MID reset missed %s: %+v", method, got)
		}
	}
}

// TestCircuitHalfOpenRecoveryRate 验证半开达到 80% 才恢复，读取快照不消费探活配额。
func TestCircuitHalfOpenRecoveryRate(t *testing.T) {
	for _, tc := range []struct {
		name   string
		passed int
		want   governor.CircuitState
	}{{"four of five", 4, governor.CircuitClosed}, {"three of five", 3, governor.CircuitOpen}} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			cb := governor.NewCircuitBreaker(func() time.Time { return now })
			rate := decimal.RequireFromString("0.80")
			cb.SetState(1, "CH", 9, "CARD", "USD", governor.CircuitOpen, 10, 5, rate, "人工熔断")
			now = now.Add(9500 * time.Millisecond)
			if got := cb.Snapshot(1, "CH", 9, "CARD", "USD"); got.CooldownLeftSec != 1 {
				t.Fatalf("expected ceil of 0.5s: %+v", got)
			}
			now = now.Add(500 * time.Millisecond)
			if got := cb.Snapshot(1, "CH", 9, "CARD", "USD"); got.State != governor.CircuitHalfOpen || got.HalfOpenDone != 0 {
				t.Fatalf("expected half-open preview: %+v", got)
			}
			for i := 0; i < 5; i++ {
				if got := cb.Evaluate(1, "CH", 9, "CARD", "USD"); got.Blocked {
					t.Fatalf("probe %d was blocked: %+v", i, got)
				}
				cb.RecordOutcome(1, "CH", 9, "CARD", "USD", i < tc.passed, 10, nil)
			}
			if got := cb.Snapshot(1, "CH", 9, "CARD", "USD"); got.State != tc.want {
				t.Fatalf("expected %s, got %+v", tc.want, got)
			}
			cb.SetState(1, "CH", 9, "CARD", "USD", governor.CircuitHalfOpen, 10, 5, rate, "人工半开")
			cb.SetState(1, "CH", 9, "CARD", "USD", governor.CircuitClosed, 10, 5, rate, "人工恢复")
			if got := cb.Snapshot(1, "CH", 9, "CARD", "USD"); got.State != governor.CircuitClosed || got.LastEvent != "人工恢复" || got.SampleCount != 0 {
				t.Fatalf("expected clean manual recovery: %+v", got)
			}
		})
	}
}

// TestQuotaGetDailyUsed 验证读取与累加使用同一时区切日规则，且保留精确小数。
func TestQuotaGetDailyUsed(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 15, 59, 0, 0, time.UTC)
	q := governor.NewQuotaTracker(nil, func() time.Time { return now })
	amount := decimal.RequireFromString("1.0025")
	if err := q.RecordUsage(ctx, governor.QuotaScopeProduct, 1, "Asia/Shanghai", amount); err != nil {
		t.Fatal(err)
	}
	if got, err := q.GetDailyUsed(ctx, governor.QuotaScopeProduct, 1, "Asia/Shanghai"); err != nil || !got.Equal(amount) {
		t.Fatalf("expected %s, got %s (%v)", amount, got, err)
	}
	now = now.Add(time.Minute)
	if got, err := q.GetDailyUsed(ctx, governor.QuotaScopeProduct, 1, "Asia/Shanghai"); err != nil || !got.IsZero() {
		t.Fatalf("expected a new local day, got %s (%v)", got, err)
	}
}

// TestCircuitRulePriorityAndLiveWindow 验证规则按 MID、通道、方向、通用排序，过期样本不进入快照。
func TestCircuitRulePriorityAndLiveWindow(t *testing.T) {
	rules := []governor.CircuitRuleSpec{
		{BizType: 0, RuleCode: "SHARED", WindowSeconds: 5},
		{BizType: 1, RuleCode: "PAYIN", WindowSeconds: 5},
		{BizType: 1, ChannelCode: "CH", RuleCode: "CHANNEL", WindowSeconds: 5},
		{BizType: 1, ChannelCode: "CH", ChannelAccountID: 9, RuleCode: "MID", WindowSeconds: 5},
	}
	for _, tc := range []struct {
		bizType int64
		channel string
		id      int64
		want    string
	}{{1, "ch", 9, "MID"}, {1, "CH", 3, "CHANNEL"}, {1, "OTHER", 9, "PAYIN"}, {2, "CH", 9, "SHARED"}} {
		if rule := governor.MatchCircuitRule(rules, tc.bizType, tc.channel, tc.id); rule == nil || rule.RuleCode != tc.want {
			t.Fatalf("expected rule %s, got %+v", tc.want, rule)
		}
	}
	now := time.Now()
	cb := governor.NewCircuitBreaker(func() time.Time { return now })
	cb.RecordOutcome(2, "CH", 9, "CARD", "USD", true, 10, rules)
	now = now.Add(6 * time.Second)
	if snap := cb.Snapshot(2, "CH", 9, "CARD", "USD"); snap.SampleCount != 0 || !snap.SuccessRate.Equal(decimal.NewFromInt(1)) {
		t.Fatalf("expected an empty current window: %+v", snap)
	}
}

// TestCircuitOutcomeOnDifferentReplica 验证选路和上游反馈落到不同副本时，冷却结束后的首笔反馈仍能推进手动半开。
func TestCircuitOutcomeOnDifferentReplica(t *testing.T) {
	now := time.Now()
	cb := governor.NewCircuitBreaker(func() time.Time { return now })
	cb.SetState(1, "CH", 9, "CARD", "USD", governor.CircuitOpen, 10, 2, decimal.Zero, "人工开启")
	now = now.Add(10 * time.Second)
	tr := cb.RecordOutcome(1, "CH", 9, "CARD", "USD", true, 10, nil)
	if !tr.Changed || tr.ToState != governor.CircuitHalfOpen {
		t.Fatalf("expected half-open transition from first outcome after cooldown: %+v", tr)
	}
	tr = cb.RecordOutcome(1, "CH", 9, "CARD", "USD", true, 10, nil)
	if !tr.Changed || tr.ToState != governor.CircuitClosed {
		t.Fatalf("expected recovery from two successes: %+v", tr)
	}
}
