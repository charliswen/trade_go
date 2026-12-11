package channel_test

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/app/channel/adapter/impls"
	"trade_go/app/channel/governor"
	"trade_go/app/channel/job/worker"
	"trade_go/app/channel/router"
)

// TestWaterLevelPollingAndRouterDrainPriority 验证余额水位轮循纯领域裁决引擎与代付高水位优先消水排序不变量：
//   - 代收可用余额 >= polling_max 或 force_drain=true 时暂停代收分配，回落后自动恢复；
//   - 代付出款后余额跌破 polling_min 时保护性跳过；
//   - 代付命中自身高水位或被高水位代收户 linked_payout_account_id 关联时，在路由排序中优先于普通高权重候选。
func TestWaterLevelPollingAndRouterDrainPriority(t *testing.T) {
	cfg := governor.PollingAccountConfig{
		AccountID:         101,
		PollingMin:        decimal.RequireFromString("1000.00"),
		PollingMax:        decimal.RequireFromString("5000.00"),
		PollingRoundLimit: decimal.RequireFromString("3000.00"),
	}

	// 1. 代收达到 polling_max -> 跳过；回落至 4999.99 -> 恢复放行
	dHigh := governor.EvaluateWaterLevelPolling(1, cfg, true, decimal.RequireFromString("5000.00"), decimal.RequireFromString("100.00"), decimal.Zero, false)
	if !dHigh.SkipPayin || dHigh.Reason != "balance_reached_polling_max" {
		t.Fatalf("expected payin skip at polling_max, got %+v", dHigh)
	}
	dNormal := governor.EvaluateWaterLevelPolling(1, cfg, true, decimal.RequireFromString("4999.99"), decimal.RequireFromString("100.00"), decimal.Zero, false)
	if dNormal.SkipPayin {
		t.Fatalf("expected payin allowed below polling_max, got %+v", dNormal)
	}

	// 2. 开启强制消水 -> 代收暂停、代付优先消水
	forceCfg := cfg
	forceCfg.ForceDrain = true
	if d := governor.EvaluateWaterLevelPolling(1, forceCfg, true, decimal.RequireFromString("2000.00"), decimal.RequireFromString("100.00"), decimal.Zero, false); !d.SkipPayin {
		t.Fatalf("expected force_drain to skip payin, got %+v", d)
	}
	if d := governor.EvaluateWaterLevelPolling(2, forceCfg, true, decimal.RequireFromString("2000.00"), decimal.RequireFromString("100.00"), decimal.Zero, false); !d.PreferDrainPayout || d.SkipPayout {
		t.Fatalf("expected force_drain to prefer drain payout, got %+v", d)
	}

	// 3. 代付出款后余额跌破 polling_min 底线 -> 保护性跳过
	dLow := governor.EvaluateWaterLevelPolling(2, cfg, true, decimal.RequireFromString("1050.00"), decimal.RequireFromString("100.00"), decimal.Zero, true)
	if !dLow.SkipPayout || dLow.Reason != "balance_below_polling_min" {
		t.Fatalf("expected payout skip below polling_min floor, got %+v", dLow)
	}

	// 4. 被高水位代收户 linked_payout_account_id 关联的代付账户 -> 优先消水
	dLinked := governor.EvaluateWaterLevelPolling(2, cfg, true, decimal.RequireFromString("2500.00"), decimal.RequireFromString("100.00"), decimal.Zero, true)
	if !dLinked.PreferDrainPayout || dLinked.SkipPayout {
		t.Fatalf("expected linked draining payin to boost payout account, got %+v", dLinked)
	}

	// 5. 单轮累计切量上限拦截
	dRound := governor.EvaluateWaterLevelPolling(1, cfg, true, decimal.RequireFromString("2000.00"), decimal.RequireFromString("500.00"), decimal.RequireFromString("2600.00"), false)
	if !dRound.SkipPayin || dRound.Reason != "polling_round_limit_exceeded" {
		t.Fatalf("expected polling round limit skip, got %+v", dRound)
	}

	// 6. 路由排序验证：代付高水位消水候选应排在更高权重的普通候选之前
	pool := []router.ProductCandidate{
		{
			ChannelID: 1, ProductID: 1, ProductCode: "PO_NORMAL", AccountID: 1, ChannelCode: "CH_A", AccountCode: "ACC_A",
			MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", DefaultWeight: 900, ProductPriority: 10,
			ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true, DrainPriority: false,
		},
		{
			ChannelID: 2, ProductID: 2, ProductCode: "PO_DRAIN", AccountID: 2, ChannelCode: "CH_B", AccountCode: "ACC_B",
			MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", DefaultWeight: 50, ProductPriority: 100,
			ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true, DrainPriority: true,
		},
	}
	res := router.EvaluateRoute(router.RouteInput{
		BizType: 2, MerchantID: 1001, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
		Amount: decimal.RequireFromString("100.00"),
	}, pool, nil, nil)
	if len(res) != 2 || res[0].ProductCode != "PO_DRAIN" || !res[0].DrainPriority {
		t.Fatalf("expected PO_DRAIN first for payout drain priority, got %+v", res)
	}
}

// TestChannelJobPublishersBasic 验证 channel_job 的 LogPublisher 与 HTTPBridgePublisher 基础边界行为。
func TestChannelJobPublishersBasic(t *testing.T) {
	if err := (worker.LogPublisher{}).Publish(context.Background(), "trade.channel.balance_low", "ACC_1", []byte(`{"ok":true}`)); err != nil {
		t.Fatalf("LogPublisher failed: %v", err)
	}
	bridge := worker.NewHTTPBridgePublisher("", "", 0)
	if err := bridge.Publish(context.Background(), "trade.channel.balance_low", "ACC_1", []byte(`{}`)); err == nil {
		t.Fatal("expected HTTPBridgePublisher with empty endpoint to fail")
	}
}

// TestImplsAdapterRegistry 验证集中注册入口 impls.NewRegistry 可无冲突注册全部内置与真实上游适配器。
func TestImplsAdapterRegistry(t *testing.T) {
	reg, err := impls.NewRegistry()
	if err != nil {
		t.Fatalf("impls.NewRegistry failed: %v", err)
	}
	for _, code := range []string{"sandbox", "payplus"} {
		if _, ok := reg.Get(code); !ok {
			t.Fatalf("expected adapter %q to be registered", code)
		}
	}
}

// TestShouldSyncBalancePolicy 验证渠道余额定时同步的账号自定义间隔与系统默认周期回退判断。
func TestShouldSyncBalancePolicy(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	defaultInterval := 300 * time.Second

	if !worker.ShouldSyncBalance(now, nil, 30, defaultInterval) {
		t.Fatal("expected first sync without lastQueryAt to be due")
	}

	recent20s := now.Add(-20 * time.Second)
	if worker.ShouldSyncBalance(now, &recent20s, 30, defaultInterval) {
		t.Fatal("expected 20s elapsed < 30s custom interval to skip")
	}

	due30s := now.Add(-30 * time.Second)
	if !worker.ShouldSyncBalance(now, &due30s, 30, defaultInterval) {
		t.Fatal("expected 30s elapsed == 30s custom interval to be due")
	}

	recent299s := now.Add(-299 * time.Second)
	if worker.ShouldSyncBalance(now, &recent299s, 0, defaultInterval) {
		t.Fatal("expected 299s elapsed < 300s default interval when accountIntervalSec=0 to skip")
	}

	due300s := now.Add(-300 * time.Second)
	if !worker.ShouldSyncBalance(now, &due300s, 0, defaultInterval) {
		t.Fatal("expected 300s elapsed == 300s default interval when accountIntervalSec=0 to be due")
	}
}

// TestProductQuotaScopeAndDailyScheduleSpec 验证产品级日限额作用域与每日启用时间（含跨午夜）校验及窗口评估。
func TestProductQuotaScopeAndDailyScheduleSpec(t *testing.T) {
	if governor.QuotaScopeProduct != "prod" {
		t.Fatalf("unexpected QuotaScopeProduct: %q", governor.QuotaScopeProduct)
	}

	tracker := governor.NewQuotaTracker(nil, func() time.Time {
		return time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	})
	if err := tracker.RecordUsage(context.Background(), governor.QuotaScopeProduct, 88, "Asia/Shanghai", decimal.RequireFromString("600.00")); err != nil {
		t.Fatalf("RecordUsage product quota failed: %v", err)
	}
	okUnder, _, err := tracker.CheckLimits(context.Background(), governor.QuotaScopeProduct, 88, "Asia/Shanghai", decimal.RequireFromString("1000.00"), decimal.Zero, decimal.RequireFromString("400.00"))
	if err != nil || !okUnder {
		t.Fatalf("expected within product daily_limit, got ok=%v err=%v", okUnder, err)
	}
	okOver, reason, err := tracker.CheckLimits(context.Background(), governor.QuotaScopeProduct, 88, "Asia/Shanghai", decimal.RequireFromString("1000.00"), decimal.Zero, decimal.RequireFromString("401.00"))
	if err != nil || okOver {
		t.Fatalf("expected product daily_limit exceeded, got ok=%v reason=%s err=%v", okOver, reason, err)
	}

	spec := governor.ScheduleSpec{
		ScheduleCode: "SCHED_PROD_TEST",
		ScheduleName: "PROD每日22点到次日06点",
		ScopeType:    governor.ScheduleScopeProduct,
		ScopeID:      88,
		ActionType:   governor.ScheduleActionOnlyInWindow,
		ScheduleType: governor.ScheduleTypeDaily,
		Timezone:     "Asia/Shanghai",
		StartTime:    "22:00",
		EndTime:      "06:00",
	}
	if err := governor.ValidateScheduleSpec(spec); err != nil {
		t.Fatalf("ValidateScheduleSpec overnight failed: %v", err)
	}
	// Asia/Shanghai 23:00 (= 15:00 UTC) 应在 22:00~06:00 窗口内放行
	inWinDec := governor.EvaluateCandidateSchedules(time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC), []governor.ScheduleSpec{spec}, 1, 1, 88)
	if inWinDec.Blocked {
		t.Fatalf("expected inside overnight window not blocked, got %+v", inWinDec)
	}
	// Asia/Shanghai 12:00 (= 04:00 UTC) 应在窗口外被拦截
	outWinDec := governor.EvaluateCandidateSchedules(time.Date(2026, 12, 9, 4, 0, 0, 0, time.UTC), []governor.ScheduleSpec{spec}, 1, 1, 88)
	if !outWinDec.Blocked {
		t.Fatalf("expected outside overnight window to be blocked, got %+v", outWinDec)
	}

	// 服务器时间 (Timezone: "Local") + 00:00~23:59 全天窗口在 23:59:30 依然放行
	allDaySpec := governor.ScheduleSpec{
		ScheduleCode: "SCHED_PROD_ALL_DAY",
		ScheduleName: "全天服务器时间",
		ScopeType:    governor.ScheduleScopeProduct,
		ScopeID:      89,
		ActionType:   governor.ScheduleActionOnlyInWindow,
		ScheduleType: governor.ScheduleTypeDaily,
		Timezone:     "Local",
		StartTime:    "00:00",
		EndTime:      "23:59",
	}
	if err := governor.ValidateScheduleSpec(allDaySpec); err != nil {
		t.Fatalf("ValidateScheduleSpec Local 00:00~23:59 failed: %v", err)
	}
	lateNight := time.Date(2026, 12, 9, 23, 59, 30, 0, time.Local)
	allDayDec := governor.EvaluateCandidateSchedules(lateNight, []governor.ScheduleSpec{allDaySpec}, 1, 1, 89)
	if allDayDec.Blocked {
		t.Fatalf("expected 00:00~23:59 Local window to stay unblocked at 23:59:30, got %+v", allDayDec)
	}
}

// TestDynamicProductCostRulesAllScenes 验证 1~8 类动态通道费用规则（含保底/封顶裁剪与 8 类返佣标记）的校验与计费行为。
func TestDynamicProductCostRulesAllScenes(t *testing.T) {
	eff := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	rules := []governor.CostRuleSpec{
		{
			RuleID:           1,
			RuleCode:         "DEFAULT_PROD",
			ChannelCode:      "PAYPLUS",
			ChannelAccountID: 1,
			ChannelProductID: 101,
			BizType:          1,
			FeeScene:         governor.FeeSceneSuccessTx,
			CalcMode:         governor.CalcModeMixed,
			Rate:             decimal.RequireFromString("0.012"),
			FixedFee:         decimal.RequireFromString("0.20"),
			MinFee:           decimal.RequireFromString("0.50"),
			MaxFee:           decimal.RequireFromString("200.00"),
			EffectiveAt:      eff,
		},
		{
			RuleID:           2,
			RuleCode:         "REFUND_PROD",
			ChannelCode:      "PAYPLUS",
			ChannelAccountID: 1,
			ChannelProductID: 101,
			BizType:          1,
			FeeScene:         governor.FeeSceneRefund,
			CalcMode:         governor.CalcModeFixedOnly,
			FixedFee:         decimal.RequireFromString("0.50"),
			EffectiveAt:      eff,
		},
		{
			RuleID:           3,
			RuleCode:         "3DS_PROD",
			ChannelCode:      "PAYPLUS",
			ChannelAccountID: 1,
			ChannelProductID: 101,
			BizType:          1,
			FeeScene:         governor.FeeScene3DS,
			CalcMode:         governor.CalcModeRateOnly,
			Rate:             decimal.RequireFromString("0.003"),
			EffectiveAt:      eff,
		},
		{
			RuleID:           4,
			RuleCode:         "REBATE_PROD",
			ChannelCode:      "PAYPLUS",
			ChannelAccountID: 1,
			ChannelProductID: 101,
			BizType:          1,
			FeeScene:         governor.FeeSceneRebate,
			CalcMode:         governor.CalcModeMixed,
			Rate:             decimal.RequireFromString("0.005"),
			FixedFee:         decimal.RequireFromString("0.00"),
			EffectiveAt:      eff,
		},
	}

	for _, r := range rules {
		if err := governor.ValidateCostRuleSpec(r); err != nil {
			t.Fatalf("ValidateCostRuleSpec scene=%d failed: %v", r.FeeScene, err)
		}
	}

	// 小额 10 BRL: 10*0.012+0.20=0.32 -> 触发保底 0.50
	resMin := governor.CalculateChannelCost(governor.CostCalcInput{
		ChannelCode:      "PAYPLUS",
		ChannelAccountID: 1,
		ChannelProductID: 101,
		BizType:          1,
		FeeScene:         governor.FeeSceneSuccessTx,
		Currency:         "BRL",
		Amount:           decimal.RequireFromString("10"),
		At:               eff.Add(time.Hour),
	}, rules)
	if !resMin.Matched || !resMin.FeeAmount.Equal(decimal.RequireFromString("0.50")) {
		t.Fatalf("expected min fee 0.50, got %+v", resMin)
	}

	// 超大额 50000 BRL: 50000*0.012+0.20=600.20 -> 触发封顶 200.00
	resMax := governor.CalculateChannelCost(governor.CostCalcInput{
		ChannelCode:      "PAYPLUS",
		ChannelAccountID: 1,
		ChannelProductID: 101,
		BizType:          1,
		FeeScene:         governor.FeeSceneSuccessTx,
		Currency:         "BRL",
		Amount:           decimal.RequireFromString("50000"),
		At:               eff.Add(time.Hour),
	}, rules)
	if !resMax.Matched || !resMax.FeeAmount.Equal(decimal.RequireFromString("200.00")) {
		t.Fatalf("expected max fee 200.00, got %+v", resMax)
	}

	// 场景 8 返佣标记 IsRebate=true
	resRebate := governor.CalculateChannelCost(governor.CostCalcInput{
		ChannelCode:      "PAYPLUS",
		ChannelAccountID: 1,
		ChannelProductID: 101,
		BizType:          1,
		FeeScene:         governor.FeeSceneRebate,
		Currency:         "BRL",
		Amount:           decimal.RequireFromString("1000"),
		At:               eff.Add(time.Hour),
	}, rules)
	if !resRebate.Matched || !resRebate.IsRebate || !resRebate.FeeAmount.Equal(decimal.RequireFromString("5.00")) {
		t.Fatalf("expected rebate 5.00 with IsRebate=true, got %+v", resRebate)
	}
}
