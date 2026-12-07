package ledger_test

import (
	"testing"

	"trade_go/app/ledger/kernel"
)

// TestValidateAccountStatus 验证资金账户状态枚举边界校验（仅允许 1..4）。
func TestValidateAccountStatus(t *testing.T) {
	for _, valid := range []int32{1, 2, 3, 4} {
		if err := kernel.ValidateAccountStatus(valid); err != nil {
			t.Fatalf("expected status %d to be valid, got %v", valid, err)
		}
	}
	for _, invalid := range []int32{0, -1, 5} {
		if err := kernel.ValidateAccountStatus(invalid); err == nil {
			t.Fatalf("expected status %d to be rejected", invalid)
		}
	}
}

// TestValidateAndNormalizeAccountPolicy 验证账户结算策略规范化、T+0 自动归零天数与非法时区/费率拦截。
func TestValidateAndNormalizeAccountPolicy(t *testing.T) {
	// 场景 1：实时 T+0 强制归零 settle_days 并补全默认 HH:mm 与 UTC 时区
	normReal, err := kernel.ValidateAndNormalizeAccountPolicy(kernel.AccountPolicyInput{
		SettleCycleType:       int32(kernel.SettleCycleReal),
		SettleDays:            7,
		RollingReserveEnabled: true,
		RollingReserveRate:    "0.1",
		RollingReserveCap:     "5000",
		FixedReserveTarget:    "1000.5",
		AdvanceEnabled:        true,
		AdvanceLimit:          "2000",
		AdvanceAutoRepay:      true,
		WithdrawFeeType:       3,
		WithdrawFeeRate:       "0.005",
		WithdrawFeeFixed:      "2",
		WithdrawFxMarkup:      "0.003",
	})
	if err != nil {
		t.Fatalf("expected valid T+0 policy, got %v", err)
	}
	if normReal.SettleDays != 0 || normReal.SettleTime != "00:00" || normReal.SettleTimezone != "UTC" || normReal.RollingReserveDays != 90 {
		t.Fatalf("unexpected T+0 defaults: %+v", normReal)
	}
	if normReal.RollingReserveRate.StringFixed(8) != "0.10000000" || normReal.FixedReserveTarget.StringFixed(6) != "1000.500000" {
		t.Fatalf("unexpected decimal rounding: %+v", normReal)
	}

	// 场景 2：非法 IANA 时区 / 时间格式 / 滚保开启未填比例 / 负值拦截
	invalidCases := []struct {
		name string
		in   kernel.AccountPolicyInput
	}{
		{
			name: "invalid_timezone",
			in:   kernel.AccountPolicyInput{SettleCycleType: 1, SettleDays: 1, SettleTimezone: "Mars/Olympus"},
		},
		{
			name: "invalid_hhmm",
			in:   kernel.AccountPolicyInput{SettleCycleType: 1, SettleDays: 1, SettleTime: "25:99"},
		},
		{
			name: "rolling_enabled_zero_rate",
			in:   kernel.AccountPolicyInput{SettleCycleType: 2, SettleDays: 2, RollingReserveEnabled: true, RollingReserveRate: "0"},
		},
		{
			name: "negative_advance_limit",
			in:   kernel.AccountPolicyInput{SettleCycleType: 3, AdvanceLimit: "-100"},
		},
		{
			name: "withdraw_rate_ge_one",
			in:   kernel.AccountPolicyInput{SettleCycleType: 3, WithdrawFeeType: 2, WithdrawFeeRate: "1.0"},
		},
	}
	for _, tc := range invalidCases {
		if _, err := kernel.ValidateAndNormalizeAccountPolicy(tc.in); err == nil {
			t.Fatalf("expected validation error for case %s", tc.name)
		}
	}
}
