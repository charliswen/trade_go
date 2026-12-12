package payout_test

import (
	"testing"

	"github.com/shopspring/decimal"

	"trade_go/app/payout/fee"
)

// TestPayoutFeeVolumeTiers 验证代付收费引擎对单笔金额（TierType=1）、日累计量（TierType=2）与月累计量（TierType=3）
// 阶梯区间的精确匹配，确保未达到累计量门槛时不会误命中高阶梯优惠费率。
func TestPayoutFeeVolumeTiers(t *testing.T) {
	rules := []fee.Rule{
		{
			RuleCode:    "BASE_DEFAULT",
			TargetType:  fee.TargetMerchant,
			TargetValue: "1001",
			FeeScene:    fee.ScenePayoutSuccess,
			Currency:    "USD",
			TierType:    fee.TierTypeNone,
			CalcMode:    fee.CalcModeRate,
			Rate:        decimal.RequireFromString("0.02"), // 2%
			Priority:    100,
			Status:      1,
		},
		{
			RuleCode:      "DAILY_HIGH_VOL",
			TargetType:    fee.TargetMerchant,
			TargetValue:   "1001",
			FeeScene:      fee.ScenePayoutSuccess,
			Currency:      "USD",
			TierType:      fee.TierTypeDailyVolume,
			TierMinAmount: decimal.RequireFromString("10000"),
			TierMaxAmount: decimal.RequireFromString("50000"),
			CalcMode:      fee.CalcModeRate,
			Rate:          decimal.RequireFromString("0.015"), // 1.5%
			Priority:      50,
			Status:        1,
		},
		{
			RuleCode:      "MONTHLY_VIP_VOL",
			TargetType:    fee.TargetMerchant,
			TargetValue:   "1001",
			FeeScene:      fee.ScenePayoutSuccess,
			Currency:      "USD",
			TierType:      fee.TierTypeMonthlyVolume,
			TierMinAmount: decimal.RequireFromString("100000"),
			CalcMode:      fee.CalcModeRate,
			Rate:          decimal.RequireFromString("0.01"), // 1.0%
			Priority:      10,
			Status:        1,
		},
	}

	// 1. 日累计 500、月累计 2000：未达日/月阶梯门槛，必须回落至基础规则 BASE_DEFAULT（2%）
	resLow := fee.Calculate(fee.CalcInput{
		FeeScene:      fee.ScenePayoutSuccess,
		MerchantID:    1001,
		Currency:      "USD",
		Amount:        decimal.RequireFromString("100"),
		DailyVolume:   decimal.RequireFromString("500"),
		MonthlyVolume: decimal.RequireFromString("2000"),
	}, rules)
	if !resLow.Matched || resLow.RuleCode != "BASE_DEFAULT" || !resLow.FeeAmount.Equal(decimal.RequireFromString("2")) {
		t.Fatalf("expected BASE_DEFAULT fee=2, got %+v", resLow)
	}

	// 2. 日累计 15000（命中 DAILY_HIGH_VOL）、月累计 40000（未达月阶梯）：必须命中 DAILY_HIGH_VOL（1.5%）
	resDaily := fee.Calculate(fee.CalcInput{
		FeeScene:      fee.ScenePayoutSuccess,
		MerchantID:    1001,
		Currency:      "USD",
		Amount:        decimal.RequireFromString("100"),
		DailyVolume:   decimal.RequireFromString("15000"),
		MonthlyVolume: decimal.RequireFromString("40000"),
	}, rules)
	if !resDaily.Matched || resDaily.RuleCode != "DAILY_HIGH_VOL" || !resDaily.FeeAmount.Equal(decimal.RequireFromString("1.5")) {
		t.Fatalf("expected DAILY_HIGH_VOL fee=1.5, got %+v", resDaily)
	}

	// 3. 月累计 120000（同时满足更高优先级 MONTHLY_VIP_VOL）：必须命中 MONTHLY_VIP_VOL（1.0%）
	resMonthly := fee.Calculate(fee.CalcInput{
		FeeScene:      fee.ScenePayoutSuccess,
		MerchantID:    1001,
		Currency:      "USD",
		Amount:        decimal.RequireFromString("100"),
		DailyVolume:   decimal.RequireFromString("20000"),
		MonthlyVolume: decimal.RequireFromString("120000"),
	}, rules)
	if !resMonthly.Matched || resMonthly.RuleCode != "MONTHLY_VIP_VOL" || !resMonthly.FeeAmount.Equal(decimal.RequireFromString("1")) {
		t.Fatalf("expected MONTHLY_VIP_VOL fee=1, got %+v", resMonthly)
	}
}
