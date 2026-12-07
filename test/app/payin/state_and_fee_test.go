package payin_test

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/app/payin/fee"
	"trade_go/app/payin/statemachine"
)

// TestPayinStateMachineInvariants 验证代收订单状态机核心资金安全不变量：
//   - 允许 INIT -> PENDING -> SUCCESS / FAILED / CLOSED；
//   - 终态（SUCCESS / FAILED / CLOSED）严禁回退或逆转；
//   - 上游 UNKNOWN 状态永不可映射为 FAILED。
func TestPayinStateMachineInvariants(t *testing.T) {
	if !statemachine.CanTransition(statemachine.OrderStatusInit, statemachine.OrderStatusPending) {
		t.Fatal("INIT -> PENDING should be allowed")
	}
	if !statemachine.CanTransition(statemachine.OrderStatusPending, statemachine.OrderStatusSuccess) {
		t.Fatal("PENDING -> SUCCESS should be allowed")
	}
	if !statemachine.CanTransition(statemachine.OrderStatusPending, statemachine.OrderStatusClosed) {
		t.Fatal("PENDING -> CLOSED should be allowed")
	}
	if statemachine.CanTransition(statemachine.OrderStatusSuccess, statemachine.OrderStatusFailed) {
		t.Fatal("SUCCESS -> FAILED must be forbidden")
	}
	if statemachine.CanTransition(statemachine.OrderStatusSuccess, statemachine.OrderStatusClosed) {
		t.Fatal("SUCCESS -> CLOSED must be forbidden")
	}
	if statemachine.CanTransition(statemachine.OrderStatusFailed, statemachine.OrderStatusSuccess) {
		t.Fatal("FAILED -> SUCCESS must be forbidden")
	}

	if target, ok := statemachine.MapChannelStandardStatus("UNKNOWN"); ok || target != 0 {
		t.Fatalf("UNKNOWN must never be actionable, got target=%d ok=%v", target, ok)
	}
	if target, ok := statemachine.MapChannelStandardStatus("SUCCESS"); !ok || target != statemachine.OrderStatusSuccess {
		t.Fatalf("expected SUCCESS -> OrderStatusSuccess, got target=%d ok=%v", target, ok)
	}
	if target, ok := statemachine.MapChannelStandardStatus("FINAL_FAIL"); !ok || target != statemachine.OrderStatusFailed {
		t.Fatalf("expected FINAL_FAIL -> OrderStatusFailed, got target=%d ok=%v", target, ok)
	}
}

// TestPayinFeeCalculatorSpecificityAndCaps 验证商户代收手续费纯 decimal 精确计费引擎：
//   - 维度优先级：指定应用 > 指定商户 > 商户组 > 行业类型 > 全局默认；
//   - 支持比例 + 固定费及封底/封顶约束，全链路零浮点误差。
func TestPayinFeeCalculatorSpecificityAndCaps(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	rules := []fee.Rule{
		{
			RuleCode: "GLOBAL_DEF", TargetType: fee.TargetGlobal, FeeScene: fee.ScenePayinSuccess,
			CalcMode: fee.CalcModeRate, Rate: decimal.RequireFromString("0.05"),
			Priority: 100, EffectiveAt: now.Add(-time.Hour), Version: 1, Status: 1,
		},
		{
			RuleCode: "MERCHANT_PIX", TargetType: fee.TargetMerchant, TargetValue: "2001",
			FeeScene: fee.ScenePayinSuccess, MethodCode: "PIX", Currency: "BRL",
			CalcMode: fee.CalcModeRatePlusFix, Rate: decimal.RequireFromString("0.025"),
			FixedFee: decimal.RequireFromString("1.00"), MinFee: decimal.RequireFromString("2.00"),
			MaxFee: decimal.RequireFromString("10.00"), Priority: 50, EffectiveAt: now.Add(-time.Hour), Version: 2, Status: 1,
		},
		{
			RuleCode: "APP_SPECIAL", TargetType: fee.TargetApp, TargetValue: "9001",
			FeeScene: fee.ScenePayinSuccess, MethodCode: "PIX", Currency: "BRL",
			CalcMode: fee.CalcModeRate, Rate: decimal.RequireFromString("0.015"),
			Priority: 10, EffectiveAt: now.Add(-time.Hour), Version: 3, Status: 1,
		},
	}

	// 1. 命中商户级规则：100 * 0.025 + 1.00 = 3.50
	r1 := fee.Calculate(fee.CalcInput{
		FeeScene: fee.ScenePayinSuccess, MerchantID: 2001, MethodCode: "PIX", CountryCode: "BR",
		Currency: "BRL", Amount: decimal.RequireFromString("100.00"), Now: now,
	}, rules)
	if !r1.Matched || r1.RuleCode != "MERCHANT_PIX" || !r1.FeeAmount.Equal(decimal.RequireFromString("3.50")) {
		t.Fatalf("expected MERCHANT_PIX fee=3.50, got %+v", r1)
	}

	// 2. 小额触发封底 MinFee = 2.00（10 * 0.025 + 1.00 = 1.25 < 2.00）
	rMin := fee.Calculate(fee.CalcInput{
		FeeScene: fee.ScenePayinSuccess, MerchantID: 2001, MethodCode: "PIX", CountryCode: "BR",
		Currency: "BRL", Amount: decimal.RequireFromString("10.00"), Now: now,
	}, rules)
	if !rMin.FeeAmount.Equal(decimal.RequireFromString("2.00")) {
		t.Fatalf("expected min_fee=2.00, got %s", rMin.FeeAmount.String())
	}

	// 3. 大额触发封顶 MaxFee = 10.00（1000 * 0.025 + 1.00 = 26.00 > 10.00）
	rMax := fee.Calculate(fee.CalcInput{
		FeeScene: fee.ScenePayinSuccess, MerchantID: 2001, MethodCode: "PIX", CountryCode: "BR",
		Currency: "BRL", Amount: decimal.RequireFromString("1000.00"), Now: now,
	}, rules)
	if !rMax.FeeAmount.Equal(decimal.RequireFromString("10.00")) {
		t.Fatalf("expected max_fee=10.00, got %s", rMax.FeeAmount.String())
	}

	// 4. 指定 App 规则优先于商户规则：100 * 0.015 = 1.50
	rApp := fee.Calculate(fee.CalcInput{
		FeeScene: fee.ScenePayinSuccess, MerchantID: 2001, AppID: 9001, MethodCode: "PIX",
		CountryCode: "BR", Currency: "BRL", Amount: decimal.RequireFromString("100.00"), Now: now,
	}, rules)
	if !rApp.Matched || rApp.RuleCode != "APP_SPECIAL" || !rApp.FeeAmount.Equal(decimal.RequireFromString("1.50")) {
		t.Fatalf("expected APP_SPECIAL fee=1.50, got %+v", rApp)
	}
}
