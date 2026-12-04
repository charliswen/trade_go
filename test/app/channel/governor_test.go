package channel_test

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/channel/governor"
	"github.com/charliswen/trade_go/app/channel/router"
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
	cb.RecordOutcome(1, "CH_A", 101, false, 1200, rules)
	cb.RecordOutcome(1, "CH_A", 101, false, 1200, rules)
	trOpen := cb.RecordOutcome(1, "CH_A", 101, false, 1200, rules)
	if !trOpen.Changed || trOpen.ToState != governor.CircuitOpen || !trOpen.NotifyEnabled {
		t.Fatalf("expected CLOSED->OPEN on 3rd consecutive fail, got %+v", trOpen)
	}

	// 冷却期内应 Blocked=true
	dec := cb.Evaluate(1, "CH_A", 101)
	if !dec.Blocked || dec.State != governor.CircuitOpen {
		t.Fatalf("expected OPEN blocked during cooldown, got %+v", dec)
	}

	// 2. 推进 31 秒进入 HALF_OPEN：仅放行 2 笔探活，第 3 笔并发拦截
	now = now.Add(31 * time.Second)
	p1 := cb.Evaluate(1, "CH_A", 101)
	p2 := cb.Evaluate(1, "CH_A", 101)
	p3 := cb.Evaluate(1, "CH_A", 101)
	if p1.Blocked || p2.Blocked || !p3.Blocked || p1.State != governor.CircuitHalfOpen {
		t.Fatalf("expected exactly 2 half-open probes allowed, got p1=%+v p2=%+v p3=%+v", p1, p2, p3)
	}

	// 3. 2 笔探活全部成功 -> 自动恢复 CLOSED
	tr1 := cb.RecordOutcome(1, "CH_A", 101, true, 180, rules)
	if tr1.Changed {
		t.Fatalf("should stay HALF_OPEN after 1/2 probes, got %+v", tr1)
	}
	trRec := cb.RecordOutcome(1, "CH_A", 101, true, 160, rules)
	if !trRec.Changed || trRec.FromState != governor.CircuitHalfOpen || trRec.ToState != governor.CircuitClosed {
		t.Fatalf("expected HALF_OPEN->CLOSED after 2/2 probes, got %+v", trRec)
	}
	if decAfter := cb.Evaluate(1, "CH_A", 101); decAfter.Blocked || decAfter.State != governor.CircuitClosed {
		t.Fatalf("expected CLOSED after recovery, got %+v", decAfter)
	}

	// 4. 命中全局高延迟降权规则：不拦截但强制降权至 5，支持人工 Reset 恢复
	cb.RecordOutcome(1, "CH_B", 202, true, 2500, rules)
	trDeg := cb.RecordOutcome(1, "CH_B", 202, true, 2600, rules)
	if !trDeg.Changed || trDeg.ToState != governor.CircuitOpen {
		t.Fatalf("expected latency degrade trip, got %+v", trDeg)
	}
	decDeg := cb.Evaluate(1, "CH_B", 202)
	if decDeg.Blocked || decDeg.DegradeWeight == nil || *decDeg.DegradeWeight != 5 {
		t.Fatalf("expected non-blocked degrade weight=5, got %+v", decDeg)
	}
	trReset := cb.Reset(1, "CH_B", 202, "ops manual recover")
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
