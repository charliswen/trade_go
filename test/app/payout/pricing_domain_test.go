package payout_test

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/payout/domain"
)

// TestPayoutPricingAndPolicyDomainValidators 验证代付 2B 收费规则、阶梯区间与代付风控策略校验：
// 代付 3 类费用场景（拒绝代收场景）、阶梯金额上下限、POFR 编码，以及外/内扣、余额比例与催办/超时递增约束。
func TestPayoutPricingAndPolicyDomainValidators(t *testing.T) {
	// 1. 代付 3 类场景与拒绝超界场景
	for scene := int32(1); scene <= 3; scene++ {
		if err := domain.ValidatePayoutFeeScene(scene); err != nil {
			t.Fatalf("expected payout scene %d valid, got %v", scene, err)
		}
	}
	if err := domain.ValidatePayoutFeeScene(4); err == nil {
		t.Fatal("expected payout scene 4 rejected")
	}

	// 2. 阶梯维度：tierType=0 自动清零上下限；>0 时要求 min <= max
	tmin, tmax, err := domain.ValidateTierRange(domain.TierNone, decimal.NewFromInt(100), decimal.NewFromInt(500))
	if err != nil || !tmin.IsZero() || !tmax.IsZero() {
		t.Fatalf("expected tier none normalized to zero, got (%s, %s) err=%v", tmin, tmax, err)
	}
	if _, _, err := domain.ValidateTierRange(domain.TierSingleAmount, decimal.NewFromInt(500), decimal.NewFromInt(100)); err == nil {
		t.Fatal("expected tier_min > tier_max rejected")
	}

	// 3. POFR 规则编码
	code, err := domain.GenerateFeeRuleCode()
	if err != nil || !strings.HasPrefix(code, "POFR") || len(code) != 16 {
		t.Fatalf("unexpected payout rule_code: %q err=%v", code, err)
	}

	// 4. 代付风控策略校验（外/内扣、余额比例 (0, 1]、催办/超时递增）
	mode, ratio, thresh, err := domain.ValidatePayoutPolicy(0, "0.85", "50000", 10, 20, 30)
	if err != nil || mode != domain.DeductModeExternal || !ratio.Equal(decimal.RequireFromString("0.85")) || !thresh.Equal(decimal.RequireFromString("50000")) {
		t.Fatalf("expected valid default policy, got mode=%d ratio=%s thresh=%s err=%v", mode, ratio, thresh, err)
	}
	if _, _, _, err := domain.ValidatePayoutPolicy(domain.DeductModeInternal, "0", "0", 10, 20, 30); err == nil {
		t.Fatal("expected balance_ratio_limit=0 rejected")
	}
	if _, _, _, err := domain.ValidatePayoutPolicy(domain.DeductModeExternal, "1.2", "0", 10, 20, 30); err == nil {
		t.Fatal("expected balance_ratio_limit > 1 rejected")
	}
	if _, _, _, err := domain.ValidatePayoutPolicy(domain.DeductModeExternal, "1", "0", 20, 10, 30); err == nil {
		t.Fatal("expected remind2 <= remind1 rejected")
	}
	if _, _, _, err := domain.ValidatePayoutPolicy(domain.DeductModeExternal, "1", "0", 10, 20, 20); err == nil {
		t.Fatal("expected timeout <= remind2 rejected")
	}
}
