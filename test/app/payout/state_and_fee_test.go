package payout_test

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/app/payout/fee"
	"trade_go/app/payout/statemachine"
)

// TestPayoutStateMachineAndMoneyMath 验证代付状态机与资金分拆的核心安全不变量：
//   - UNKNOWN 永不可映射为 FAILED 或 CANCELED（绝不触发误解冻）；
//   - 外扣/内扣分拆严格守恒，内扣下 apply_amount <= fee 必须拦截；
//   - 部分成功严格满足 0 < success < apply 且 failed = apply - success。
func TestPayoutStateMachineAndMoneyMath(t *testing.T) {
	if !statemachine.CanTransition(statemachine.OrderStatusPendingConfirm, statemachine.OrderStatusQueued) {
		t.Fatal("PENDING_CONFIRM -> QUEUED should be allowed")
	}
	if !statemachine.CanTransition(statemachine.OrderStatusProcessing, statemachine.OrderStatusPartialSuccess) {
		t.Fatal("PROCESSING -> PARTIAL_SUCCESS should be allowed")
	}
	if statemachine.CanTransition(statemachine.OrderStatusSuccess, statemachine.OrderStatusFailed) {
		t.Fatal("SUCCESS -> FAILED must be forbidden")
	}
	if target, ok := statemachine.MapChannelStandardStatus("UNKNOWN"); ok || target != 0 {
		t.Fatalf("UNKNOWN must never be actionable, got target=%d ok=%v", target, ok)
	}

	// 1. 外扣：apply=100, fee=2.50 -> deduct=102.50, payee=100
	ext, err := statemachine.ComputeDeductPlan(statemachine.DeductModeExternal, decimal.RequireFromString("100"), decimal.RequireFromString("2.50"))
	if err != nil || !ext.ActualDeductAmount.Equal(decimal.RequireFromString("102.50")) || !ext.PayeeReceiveAmount.Equal(decimal.RequireFromString("100")) {
		t.Fatalf("external deduct mismatch: plan=%+v err=%v", ext, err)
	}

	// 2. 内扣：apply=100, fee=2.50 -> deduct=100, payee=97.50；若 apply <= fee 必须拒绝
	inPlan, err := statemachine.ComputeDeductPlan(statemachine.DeductModeInternal, decimal.RequireFromString("100"), decimal.RequireFromString("2.50"))
	if err != nil || !inPlan.ActualDeductAmount.Equal(decimal.RequireFromString("100")) || !inPlan.PayeeReceiveAmount.Equal(decimal.RequireFromString("97.50")) {
		t.Fatalf("internal deduct mismatch: plan=%+v err=%v", inPlan, err)
	}
	if _, err := statemachine.ComputeDeductPlan(statemachine.DeductModeInternal, decimal.RequireFromString("2.00"), decimal.RequireFromString("2.50")); err == nil {
		t.Fatal("expected internal deduct with apply <= fee to fail")
	}

	// 3. 外扣部分成功：apply=100, fee=2.50, deduct=102.50, success=60 -> failed=40, deductAmt=62.50, remainToRef=40
	ps, err := statemachine.ComputePartialSplit(
		statemachine.DeductModeExternal,
		decimal.RequireFromString("100"), decimal.RequireFromString("2.50"),
		decimal.RequireFromString("102.50"), decimal.RequireFromString("60"),
	)
	if err != nil || !ps.FailedAmount.Equal(decimal.RequireFromString("40")) ||
		!ps.DeductAmount.Equal(decimal.RequireFromString("62.50")) ||
		!ps.RemainingToRef.Equal(decimal.RequireFromString("40")) {
		t.Fatalf("partial split mismatch: ps=%+v err=%v", ps, err)
	}

	// 4. 内扣部分成功：apply=100, fee=5, actualDeduct=100, payeeReceive=95, success=60
	//    -> failed=35, deductAmt=65（清算本金60+手续费5）, remainToRef=35（零资损守恒：60+5+35=100）
	inPS, err := statemachine.ComputePartialSplit(
		statemachine.DeductModeInternal,
		decimal.RequireFromString("100"), decimal.RequireFromString("5"),
		decimal.RequireFromString("100"), decimal.RequireFromString("60"),
	)
	if err != nil || !inPS.FailedAmount.Equal(decimal.RequireFromString("35")) ||
		!inPS.DeductAmount.Equal(decimal.RequireFromString("65")) ||
		!inPS.RemainingToRef.Equal(decimal.RequireFromString("35")) {
		t.Fatalf("internal partial split mismatch: ps=%+v err=%v", inPS, err)
	}

	// 5. 内扣极小额部分成功（success < fee）：apply=100, fee=5, success=2 -> failed=93, deductAmt=7, remainToRef=93
	inSmallPS, err := statemachine.ComputePartialSplit(
		statemachine.DeductModeInternal,
		decimal.RequireFromString("100"), decimal.RequireFromString("5"),
		decimal.RequireFromString("100"), decimal.RequireFromString("2"),
	)
	if err != nil || !inSmallPS.FailedAmount.Equal(decimal.RequireFromString("93")) ||
		!inSmallPS.DeductAmount.Equal(decimal.RequireFromString("7")) ||
		!inSmallPS.RemainingToRef.Equal(decimal.RequireFromString("93")) {
		t.Fatalf("internal small partial split mismatch: ps=%+v err=%v", inSmallPS, err)
	}

	// 6. 非法部分成功（外扣 success >= apply、内扣 success >= payee_receive 或 success <= 0）必须拒绝
	if _, err := statemachine.ComputePartialSplit(statemachine.DeductModeExternal, decimal.RequireFromString("100"), decimal.Zero, decimal.RequireFromString("100"), decimal.RequireFromString("100")); err == nil {
		t.Fatal("expected external partial split with success == apply to fail")
	}
	if _, err := statemachine.ComputePartialSplit(statemachine.DeductModeInternal, decimal.RequireFromString("100"), decimal.RequireFromString("5"), decimal.RequireFromString("100"), decimal.RequireFromString("95")); err == nil {
		t.Fatal("expected internal partial split with success == payee_receive(95) to fail")
	}
}

// TestPayoutFeeCalculatorTieredAndSpecificity 验证代付纯 decimal 阶梯计费与生效维度优先级。
func TestPayoutFeeCalculatorTieredAndSpecificity(t *testing.T) {
	now := time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC)
	rules := []fee.Rule{
		{
			RuleCode: "PO_GLOBAL", TargetType: fee.TargetGlobal, FeeScene: fee.ScenePayoutSuccess,
			CalcMode: fee.CalcModeFixed, FixedFee: decimal.RequireFromString("5.00"),
			Priority: 100, EffectiveAt: now.Add(-time.Hour), Version: 1, Status: 1,
		},
		{
			RuleCode: "PO_TIER_SMALL", TargetType: fee.TargetMerchant, TargetValue: "3001",
			FeeScene: fee.ScenePayoutSuccess, Currency: "BRL", TierType: 1,
			TierMinAmount: decimal.RequireFromString("1"), TierMaxAmount: decimal.RequireFromString("200"),
			CalcMode: fee.CalcModeRatePlusFix, Rate: decimal.RequireFromString("0.015"), FixedFee: decimal.RequireFromString("1.00"),
			Priority: 20, EffectiveAt: now.Add(-time.Hour), Version: 1, Status: 1,
		},
		{
			RuleCode: "PO_TIER_LARGE", TargetType: fee.TargetMerchant, TargetValue: "3001",
			FeeScene: fee.ScenePayoutSuccess, Currency: "BRL", TierType: 1,
			TierMinAmount: decimal.RequireFromString("200.01"), TierMaxAmount: decimal.Zero,
			CalcMode: fee.CalcModeRate, Rate: decimal.RequireFromString("0.01"),
			Priority: 20, EffectiveAt: now.Add(-time.Hour), Version: 1, Status: 1,
		},
	}

	rSmall := fee.Calculate(fee.CalcInput{
		FeeScene: fee.ScenePayoutSuccess, MerchantID: 3001, Currency: "BRL", Amount: decimal.RequireFromString("100.00"), Now: now,
	}, rules)
	if !rSmall.Matched || rSmall.RuleCode != "PO_TIER_SMALL" || !rSmall.FeeAmount.Equal(decimal.RequireFromString("2.50")) {
		t.Fatalf("expected PO_TIER_SMALL fee=2.50, got %+v", rSmall)
	}

	rLarge := fee.Calculate(fee.CalcInput{
		FeeScene: fee.ScenePayoutSuccess, MerchantID: 3001, Currency: "BRL", Amount: decimal.RequireFromString("500.00"), Now: now,
	}, rules)
	if !rLarge.Matched || rLarge.RuleCode != "PO_TIER_LARGE" || !rLarge.FeeAmount.Equal(decimal.RequireFromString("5.00")) {
		t.Fatalf("expected PO_TIER_LARGE fee=5.00, got %+v", rLarge)
	}
}

// TestPayoutConfirmApproverAndExpiry 验证代付二次确认审批人白名单（JSON/逗号列表、忽略大小写与 @）以及超时过期判定。
func TestPayoutConfirmApproverAndExpiry(t *testing.T) {
	if !statemachine.IsAllowedApprover("", "anyone", 0) {
		t.Fatal("empty allowed_approvers should allow any operator")
	}
	if !statemachine.IsAllowedApprover(`["@ops_alice", "1001"]`, "OPS_ALICE", 0) {
		t.Fatal("expected case-insensitive username match without @")
	}
	if !statemachine.IsAllowedApprover("ops_alice, 1002", "other_user", 1002) {
		t.Fatal("expected match by operator_id")
	}
	if statemachine.IsAllowedApprover("ops_alice, 1002", "mallory", 9999) {
		t.Fatal("expected unlisted approver rejected")
	}

	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	if statemachine.IsConfirmExpired(now.Add(5*time.Minute), true, now) {
		t.Fatal("future expire_at must not be expired")
	}
	if !statemachine.IsConfirmExpired(now.Add(-time.Second), true, now) {
		t.Fatal("past expire_at must be expired")
	}
	if statemachine.IsConfirmExpired(now.Add(-time.Hour), false, now) {
		t.Fatal("unset expire_at (valid=false) must not be expired")
	}
}
