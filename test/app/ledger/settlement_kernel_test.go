package ledger_test

import (
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/app/ledger/kernel"
)

// TestValidateHolidayAndBusinessDays 验证节假日日历校验、周末跳过、法定休市与调休工作日顺延计算。
func TestValidateHolidayAndBusinessDays(t *testing.T) {
	if _, err := kernel.ValidateHolidayEntry("us", "2026-12-25", 1, "Christmas"); err != nil {
		t.Fatalf("valid holiday entry failed: %v", err)
	}
	if _, err := kernel.ValidateHolidayEntry("USA", "2026-12-25", 1, "bad"); !errors.Is(err, kernel.ErrInvalidHoliday) {
		t.Fatalf("expected ErrInvalidHoliday for 3-char country_code, got %v", err)
	}
	if _, err := kernel.ValidateHolidayEntry("US", "2026/12/25", 1, "bad"); !errors.Is(err, kernel.ErrInvalidHoliday) {
		t.Fatalf("expected ErrInvalidHoliday for bad date format, got %v", err)
	}
	if _, err := kernel.ValidateHolidayEntry("", "2026-10-01", 3, "bad"); !errors.Is(err, kernel.ErrInvalidHoliday) {
		t.Fatalf("expected ErrInvalidHoliday for day_type=3, got %v", err)
	}

	// 2026-10-02 为周五，若设休市（1），且 2026-10-03 周六设为调休工作日（2），
	// 从 2026-10-01（周四）顺延 T+2：第1个工作日=2026-10-03（调休），第2个工作日=2026-10-05（周一）
	overrides := map[string]int64{
		"2026-10-02": kernel.HolidayTypeOff,
		"2026-10-03": kernel.HolidayTypeWorkday,
	}
	start := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	got := kernel.AddBusinessDays(start, 2, overrides)
	want := time.Date(2026, 10, 5, 10, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("AddBusinessDays T+2 = %s, want %s", got.Format(time.RFC3339), want.Format(time.RFC3339))
	}
}

// TestCalcCommissionAmountModes 验证底价差价、交易额比例+固定额与毛利分成三类计佣模式及保底封顶边界。
func TestCalcCommissionAmountModes(t *testing.T) {
	dec := decimal.RequireFromString

	// 1. 模式1：底价差价（订单 1000，商户费 35，底价 2.5% + 1 = 26 -> 佣金 9.000000）
	res1, err := kernel.CalcCommissionAmount(kernel.CommissionCalcInput{
		Rule: kernel.CommissionRuleInput{
			CalcMode:     kernel.CommissionCalcSpread,
			BaseFeeRate:  dec("0.025"),
			BaseFixedFee: dec("1"),
		},
		OrderAmount: dec("1000"),
		MerchantFee: dec("35"),
	})
	if err != nil {
		t.Fatalf("CalcCommissionAmount spread failed: %v", err)
	}
	if !res1.BaseFeeAmount.Equal(dec("26")) || !res1.CommissionAmount.Equal(dec("9")) {
		t.Fatalf("spread result mismatch: %+v", res1)
	}

	// 倒挂场景（商户费 20 < 底价 26）：差价佣金应归零，不得产生负数
	res1Neg, err := kernel.CalcCommissionAmount(kernel.CommissionCalcInput{
		Rule: kernel.CommissionRuleInput{
			CalcMode:      kernel.CommissionCalcSpread,
			BaseFeeRate:   dec("0.025"),
			BaseFixedFee:  dec("1"),
			MinCommAmount: dec("2"),
		},
		OrderAmount: dec("1000"),
		MerchantFee: dec("20"),
	})
	if err != nil || !res1Neg.CommissionAmount.IsZero() {
		t.Fatalf("negative spread should clamp to 0, got %+v err=%v", res1Neg, err)
	}

	// 2. 模式2：交易额比例+固定 + 封顶限制（1000 * 1% + 5 = 15 -> 封顶 12）
	res2, err := kernel.CalcCommissionAmount(kernel.CommissionCalcInput{
		Rule: kernel.CommissionRuleInput{
			CalcMode:        kernel.CommissionCalcRateFixed,
			CommRate:        dec("0.01"),
			CommFixedAmount: dec("5"),
			MaxCommAmount:   dec("12"),
		},
		OrderAmount: dec("1000"),
		MerchantFee: dec("30"),
	})
	if err != nil || !res2.CommissionAmount.Equal(dec("12")) {
		t.Fatalf("rate+fixed capped mismatch: got %+v err=%v", res2, err)
	}

	// 3. 模式3：毛利分成 + 保底限制（毛利 10 * 20% = 2 -> 保底 3）
	res3, err := kernel.CalcCommissionAmount(kernel.CommissionCalcInput{
		Rule: kernel.CommissionRuleInput{
			CalcMode:      kernel.CommissionCalcProfitShare,
			CommRate:      dec("0.2"),
			MinCommAmount: dec("3"),
		},
		OrderAmount: dec("500"),
		MerchantFee: dec("20"),
		GrossProfit: dec("10"),
	})
	if err != nil || !res3.CommissionAmount.Equal(dec("3")) {
		t.Fatalf("profit share min clamp mismatch: got %+v err=%v", res3, err)
	}
}

// TestValidateCommissionRuleAndPlan 验证返佣规则与定时结算方案的字段边界与互斥校验。
func TestValidateCommissionRuleAndPlan(t *testing.T) {
	dec := decimal.RequireFromString

	if err := kernel.ValidateCommissionRule(kernel.BeneficiaryAgent, 1, kernel.CommissionCalcSpread, "BRL", kernel.CommissionRuleInput{
		BaseFeeRate:   dec("0.02"),
		MinCommAmount: dec("5"),
		MaxCommAmount: dec("10"),
	}); err != nil {
		t.Fatalf("valid rule failed: %v", err)
	}

	if err := kernel.ValidateCommissionRule(kernel.BeneficiaryAgent, 1, kernel.CommissionCalcSpread, "BRL", kernel.CommissionRuleInput{
		MinCommAmount: dec("20"),
		MaxCommAmount: dec("10"),
	}); !errors.Is(err, kernel.ErrInvalidCommissionRule) {
		t.Fatalf("expected ErrInvalidCommissionRule when min > max, got %v", err)
	}

	// payout_mode=2（线下/USDT打款）不允许开启 auto_approve
	if err := kernel.ValidateCommissionPlan(kernel.CommissionPlanSpec{
		BeneficiaryType: kernel.BeneficiaryReferrer,
		SettleCycle:     3,
		SettleDay:       1,
		SettleTime:      "02:00",
		SettleTimezone:  "UTC",
		MinPayoutAmount: decimal.NewFromInt(100),
		PayoutMode:      2,
		AutoApprove:     true,
	}, "USD"); !errors.Is(err, kernel.ErrInvalidCommissionPlan) {
		t.Fatalf("expected ErrInvalidCommissionPlan when auto_approve=true for payout_mode=2, got %v", err)
	}

	if err := kernel.ValidateCommissionPlan(kernel.CommissionPlanSpec{
		BeneficiaryType: kernel.BeneficiaryAgent,
		SettleCycle:     5,
		SettleDay:       15,
		SettleTime:      "03:30",
		SettleTimezone:  "America/Sao_Paulo",
		MinPayoutAmount: decimal.NewFromInt(50),
		PayoutMode:      1,
		AutoApprove:     true,
	}, "BRL"); err != nil {
		t.Fatalf("valid monthly plan failed: %v", err)
	}
}

// TestCalcStatementNetPayableAndCarryOver 验证周期返佣结算单净应付汇总与未达起付门槛自动滚存机制。
func TestCalcStatementNetPayableAndCarryOver(t *testing.T) {
	dec := decimal.RequireFromString

	// 1. 达标场景：40 + 120 - 30 + 10 = 140 >= 100
	okRes, err := kernel.CalcStatementNetPayable(kernel.StatementSummaryInput{
		CarryOverIn:        dec("40"),
		GrossComm:          dec("120"),
		Clawback:           dec("30"),
		ManualAdjust:       dec("10"),
		MinPayoutThreshold: dec("100"),
	})
	if err != nil {
		t.Fatalf("CalcStatementNetPayable failed: %v", err)
	}
	if okRes.ShouldCarryOver || !okRes.PayoutAmount.Equal(dec("140")) || okRes.InitialStatus != kernel.StatementStatusPending {
		t.Fatalf("unexpected payable summary: %+v", okRes)
	}

	// 2. 未达起付门槛自动滚存：10 + 70 = 80 < 100
	carryRes, err := kernel.CalcStatementNetPayable(kernel.StatementSummaryInput{
		CarryOverIn:        dec("10"),
		GrossComm:          dec("70"),
		Clawback:           decimal.Zero,
		ManualAdjust:       decimal.Zero,
		MinPayoutThreshold: dec("100"),
	})
	if err != nil {
		t.Fatalf("CalcStatementNetPayable carry-over failed: %v", err)
	}
	if !carryRes.ShouldCarryOver || !carryRes.CarryOverOut.Equal(dec("80")) || !carryRes.PayoutAmount.IsZero() || carryRes.InitialStatus != kernel.StatementStatusCarryOver {
		t.Fatalf("unexpected carry-over summary: %+v", carryRes)
	}

	// 3. 倒扣超过当期佣金导致净额为负：20 - 50 = -30 -> 负额滚存下期
	negRes, err := kernel.CalcStatementNetPayable(kernel.StatementSummaryInput{
		GrossComm:          dec("20"),
		Clawback:           dec("50"),
		MinPayoutThreshold: decimal.Zero,
	})
	if err != nil || !negRes.ShouldCarryOver || !negRes.CarryOverOut.Equal(dec("-30")) {
		t.Fatalf("negative net should carry over -30, got %+v err=%v", negRes, err)
	}
}

// TestPlanCommissionPayoutBalanced 验证返佣结算单发放入托管余额的双边复式分录借贷平衡与风控状态拦截。
func TestPlanCommissionPayoutBalanced(t *testing.T) {
	dec := decimal.RequireFromString

	beneficiary := kernel.AccountState{
		ID:               10,
		AccountNo:        "ACC_AGT_10_BRL",
		OwnerType:        kernel.OwnerAgent,
		OwnerID:          10,
		AccountSubType:   kernel.SubTypeMain,
		Currency:         "BRL",
		Status:           kernel.AccountStatusNormal,
		AvailableBalance: dec("100"),
	}
	commPayable := kernel.AccountState{
		ID:               2,
		AccountNo:        "ACC_PLT_0_PLATFORM_COMM_PAYABLE_BRL",
		OwnerType:        kernel.OwnerPlatform,
		OwnerID:          0,
		AccountSubType:   kernel.SubTypePlatformCommPayable,
		Currency:         "BRL",
		Status:           kernel.AccountStatusNormal,
		AvailableBalance: dec("500"),
	}

	plan, err := kernel.PlanCommissionPayout(kernel.CommissionPayoutInput{
		StatementNo:        "CS20261208001",
		PayoutAmount:       dec("250"),
		BeneficiaryAccount: beneficiary,
		CommPayableAccount: commPayable,
	})
	if err != nil {
		t.Fatalf("PlanCommissionPayout failed: %v", err)
	}
	if err := kernel.VerifyBalanced(plan.Entries); err != nil {
		t.Fatalf("PlanCommissionPayout entries unbalanced: %v", err)
	}
	if !plan.AfterPrimary.AvailableBalance.Equal(dec("350")) || !plan.AfterCounter.AvailableBalance.Equal(dec("250")) {
		t.Fatalf("unexpected balances after payout: primary=%s counter=%s", plan.AfterPrimary.AvailableBalance, plan.AfterCounter.AvailableBalance)
	}

	// 全冻结受益账户禁止发放
	frozen := beneficiary
	frozen.Status = kernel.AccountStatusFreezeAll
	if _, err := kernel.PlanCommissionPayout(kernel.CommissionPayoutInput{
		StatementNo:        "CS20261208002",
		PayoutAmount:       dec("50"),
		BeneficiaryAccount: frozen,
		CommPayableAccount: commPayable,
	}); !errors.Is(err, kernel.ErrAccountRestricted) {
		t.Fatalf("expected ErrAccountRestricted for frozen beneficiary, got %v", err)
	}
}

// TestNormalizeNagerHolidays 验证 Nager.Date 原始节假日数据的区域过滤、同日合并去重、名称截断及边界校验。
func TestNormalizeNagerHolidays(t *testing.T) {
	raw := []kernel.NagerHolidayItem{
		{Date: "2026-04-21", Name: "Tiradentes", Global: true},
		{Date: "2026-01-01", Name: "New Year's Day", Global: true},
		{Date: "2026-04-21", Name: "Tiradentes", Global: true}, // 同名重复应去重
		{Date: "2026-04-21", Name: "Special Commemoration With Very Long Descriptive Holiday Name Beyond 64 Characters", Global: true},
		{Date: "2026-07-09", Name: "State Revolution Day", Global: false}, // 地方性假日
		{Date: "2025-12-25", Name: "Wrong Year", Global: true},
	}

	// 1. 默认不包含地方性假日（includeRegional=false）
	globalOnly, err := kernel.NormalizeNagerHolidays("br", 2026, raw, false)
	if err != nil {
		t.Fatalf("NormalizeNagerHolidays globalOnly failed: %v", err)
	}
	if len(globalOnly) != 2 {
		t.Fatalf("expected 2 global entries, got %d", len(globalOnly))
	}
	if globalOnly[0].CountryCode != "BR" || globalOnly[0].Date.Format("2006-01-02") != "2026-01-01" {
		t.Fatalf("expected sorted first entry 2026-01-01 BR, got %+v", globalOnly[0])
	}
	if len([]rune(globalOnly[1].Name)) > 64 {
		t.Fatalf("merged holiday name length=%d exceeds 64 runes", len([]rune(globalOnly[1].Name)))
	}

	// 2. 开启 includeRegional=true 时应包含 2026-07-09
	withReg, err := kernel.NormalizeNagerHolidays("BR", 2026, raw, true)
	if err != nil || len(withReg) != 3 {
		t.Fatalf("expected 3 entries when includeRegional=true, got %d err=%v", len(withReg), err)
	}

	// 3. 非法国家码与非法年份拦截
	if _, err := kernel.NormalizeNagerHolidays("", 2026, raw, false); !errors.Is(err, kernel.ErrInvalidHoliday) {
		t.Fatalf("expected ErrInvalidHoliday for empty country_code, got %v", err)
	}
	if _, err := kernel.NormalizeNagerHolidays("BR", 1999, raw, false); !errors.Is(err, kernel.ErrInvalidHoliday) {
		t.Fatalf("expected ErrInvalidHoliday for year 1999, got %v", err)
	}
}
