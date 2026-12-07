package payin_test

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/payin/domain"
)

// TestPayinPricingDomainValidators 验证代收 2B 定价与限额领域的纯十进制校验规则：
// 限额上下限一致、5 级目标维度归一化、代收 6 类费用场景、4 种计费方式、封底/封顶区间、生效时间窗及规则编码生成。
func TestPayinPricingDomainValidators(t *testing.T) {
	// 1. 限额与非负金额校验
	if _, err := domain.ParseNonNegativeDecimal("-1.00", "min_amount"); err == nil {
		t.Fatal("expected negative amount rejected")
	}
	minAmt, _ := domain.ParseNonNegativeDecimal("10.00", "min_amount")
	maxAmt, _ := domain.ParseNonNegativeDecimal("1000.00", "max_amount")
	daily, _ := domain.ParseNonNegativeDecimal("5000.00", "daily_limit")
	if err := domain.ValidateAmountLimits(minAmt, maxAmt, daily); err != nil {
		t.Fatalf("expected valid limits, got %v", err)
	}
	if err := domain.ValidateAmountLimits(decimal.NewFromInt(2000), maxAmt, daily); err == nil {
		t.Fatal("expected min_amount > max_amount rejected")
	}
	if err := domain.ValidateAmountLimits(minAmt, maxAmt, decimal.NewFromInt(500)); err == nil {
		t.Fatal("expected daily_limit < max_amount rejected")
	}

	// 2. 5 级目标维度校验
	if tt, tv, err := domain.NormalizeFeeRuleTarget(domain.TargetGlobal, ""); err != nil || tt != 1 || tv != "" {
		t.Fatalf("expected global target accepted, got %d/%q err=%v", tt, tv, err)
	}
	if _, _, err := domain.NormalizeFeeRuleTarget(domain.TargetGlobal, "123"); err == nil {
		t.Fatal("expected non-empty target_value rejected for global rule")
	}
	if _, tv, err := domain.NormalizeFeeRuleTarget(domain.TargetBusinessType, "game"); err != nil || tv != "GAME" {
		t.Fatalf("expected GAME normalized, got %q err=%v", tv, err)
	}
	if _, tv, err := domain.NormalizeFeeRuleTarget(domain.TargetMerchant, "1001"); err != nil || tv != "1001" {
		t.Fatalf("expected merchant id 1001, got %q err=%v", tv, err)
	}
	if _, _, err := domain.NormalizeFeeRuleTarget(domain.TargetMerchant, "abc"); err == nil {
		t.Fatal("expected non-numeric merchant target_value rejected")
	}

	// 3. 代收 6 类费用场景与 4 种计费方式
	for scene := int32(1); scene <= 6; scene++ {
		if err := domain.ValidatePayinFeeScene(scene); err != nil {
			t.Fatalf("expected scene %d valid, got %v", scene, err)
		}
	}
	if err := domain.ValidatePayinFeeScene(7); err == nil {
		t.Fatal("expected scene 7 rejected")
	}
	if err := domain.ValidatePayinFeeValues(
		domain.CalcModeRatePlusFixed,
		decimal.RequireFromString("0.035"),
		decimal.RequireFromString("0.30"),
		decimal.RequireFromString("0.50"),
		decimal.RequireFromString("50.00"),
	); err != nil {
		t.Fatalf("expected valid fee values, got %v", err)
	}
	if err := domain.ValidatePayinFeeValues(domain.CalcModeRate, decimal.RequireFromString("1.5"), decimal.Zero, decimal.Zero, decimal.Zero); err == nil {
		t.Fatal("expected rate > 1 rejected")
	}
	if err := domain.ValidatePayinFeeValues(domain.CalcModeFixed, decimal.Zero, decimal.NewFromInt(1), decimal.NewFromInt(20), decimal.NewFromInt(10)); err == nil {
		t.Fatal("expected min_fee > max_fee rejected")
	}

	// 4. 生效时间窗与 PIFR 编码生成
	now := time.Now().UTC()
	if err := domain.ValidateEffectiveWindow(now, sql.NullTime{Time: now.Add(-time.Hour), Valid: true}); err == nil {
		t.Fatal("expected expired_at <= effective_at rejected")
	}
	code, err := domain.GenerateFeeRuleCode()
	if err != nil || !strings.HasPrefix(code, "PIFR") || len(code) != 16 {
		t.Fatalf("unexpected rule_code: %q err=%v", code, err)
	}
}
