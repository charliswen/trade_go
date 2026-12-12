package ledger_test

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/app/ledger/kernel"
)

// TestPlanPayinCreditTNWithHolidayOverrides 验证 T+N 工作日结算正确跳过周末与法定节假日、并尊重调休工作日覆盖。
func TestPlanPayinCreditTNWithHolidayOverrides(t *testing.T) {
	// 2026-12-11 为周五（UTC）：
	// - 12-12（周六）配置为调休工作日（day_type=2） -> 第 1 个工作日
	// - 12-13（周日）正常周末 -> 跳过
	// - 12-14（周一）配置为法定休市（day_type=1） -> 跳过
	// - 12-15（周二）正常工作日 -> 第 2 个工作日
	now := time.Date(2026, 12, 11, 10, 30, 0, 0, time.UTC)
	policy := kernel.PolicySnapshot{
		SettleCycleType: kernel.SettleCycleTN,
		SettleDays:      2,
	}
	overrides := map[string]int64{
		"2026-12-12": kernel.HolidayTypeWorkday,
		"2026-12-14": kernel.HolidayTypeOff,
	}

	plan, err := kernel.PlanPayinCredit(kernel.PayinCreditInput{
		OrderNo:          "PI2612110001",
		Currency:         "BRL",
		OrderAmount:      decimal.RequireFromString("100.00"),
		MerchantFee:      decimal.RequireFromString("2.00"),
		Now:              now,
		MerchantAccount:  kernel.AccountState{ID: 1, OwnerType: kernel.OwnerMerchant, OwnerID: 10, Currency: "BRL", Status: kernel.AccountStatusNormal},
		ClearingAccount:  kernel.AccountState{ID: 2, OwnerType: kernel.OwnerPlatform, OwnerID: 0, Currency: "BRL", Status: kernel.AccountStatusNormal},
		FeeAccount:       kernel.AccountState{ID: 3, OwnerType: kernel.OwnerPlatform, OwnerID: 0, Currency: "BRL", Status: kernel.AccountStatusNormal},
		AdvanceAccount:   kernel.AccountState{ID: 4, OwnerType: kernel.OwnerPlatform, OwnerID: 0, Currency: "BRL", Status: kernel.AccountStatusNormal},
		Policy:           policy,
		HolidayOverrides: overrides,
	})
	if err != nil {
		t.Fatalf("PlanPayinCredit failed: %v", err)
	}
	if !plan.SettleToPending {
		t.Fatalf("expected SettleToPending=true for T+2")
	}
	if got := plan.SettleAt.UTC().Format("2006-01-02"); got != "2026-12-15" {
		t.Fatalf("expected SettleAt=2026-12-15, got %s", got)
	}
	if err := kernel.VerifyBalanced(plan.Entries); err != nil {
		t.Fatalf("entries not balanced: %v", err)
	}
}

// TestPlanDepositCreditWithWaterfall 验证商户内充审核通过后触发三级自动抵扣瀑布（待补扣 -> 预支归还 -> 定额保补足）且借贷恒等。
func TestPlanDepositCreditWithWaterfall(t *testing.T) {
	merchantAcc := kernel.AccountState{
		ID:                  11,
		OwnerType:           kernel.OwnerMerchant,
		OwnerID:             100,
		Currency:            "USD",
		Status:              kernel.AccountStatusNormal,
		AvailableBalance:    decimal.Zero,
		FixedReserveBalance: decimal.RequireFromString("20.00"),
		AdvanceBalance:      decimal.RequireFromString("35.00"),
	}
	clearingAcc := kernel.AccountState{ID: 12, OwnerType: kernel.OwnerPlatform, Currency: "USD", Status: kernel.AccountStatusNormal}
	advanceAcc := kernel.AccountState{ID: 13, OwnerType: kernel.OwnerPlatform, Currency: "USD", Status: kernel.AccountStatusNormal}

	policy := kernel.PolicySnapshot{
		AdvanceAutoRepay:     true,
		FixedReserveTarget:   decimal.RequireFromString("50.00"),
		FixedReserveAutoFill: true,
	}

	plan, err := kernel.PlanDepositCreditWithWaterfall(kernel.DepositWaterfallInput{
		DepositNo:       "DEP2612120001",
		CreditAmount:    decimal.RequireFromString("100.00"),
		MerchantAccount: merchantAcc,
		ClearingAccount: clearingAcc,
		AdvanceAccount:  advanceAcc,
		Policy:          policy,
		PendingDeducts: []kernel.PendingDeductSnapshot{
			{ID: 1, DeductNo: "PD001", RemainAmount: decimal.RequireFromString("25.00")},
		},
		OpenAdvances: []kernel.AdvanceSnapshot{
			{ID: 2, AdvanceNo: "ADV001", RemainAmount: decimal.RequireFromString("35.00")},
		},
	})
	if err != nil {
		t.Fatalf("PlanDepositCreditWithWaterfall failed: %v", err)
	}
	if err := kernel.VerifyBalanced(plan.Entries); err != nil {
		t.Fatalf("entries not balanced: %v", err)
	}
	if !plan.PendingDeductTotal.Equal(decimal.RequireFromString("25.00")) {
		t.Fatalf("expected PendingDeductTotal=25, got %s", plan.PendingDeductTotal)
	}
	if !plan.AdvanceRepaidTotal.Equal(decimal.RequireFromString("35.00")) {
		t.Fatalf("expected AdvanceRepaidTotal=35, got %s", plan.AdvanceRepaidTotal)
	}
	// 定额保证金目标 50 - 已有 20 = 缺口 30，全部补足后可用余额剩余 100 - 25 - 35 - 30 = 10
	if !plan.FixedReserveFilled.Equal(decimal.RequireFromString("30.00")) {
		t.Fatalf("expected FixedReserveFilled=30, got %s", plan.FixedReserveFilled)
	}
	if !plan.AfterMerchant.AvailableBalance.Equal(decimal.RequireFromString("10.00")) {
		t.Fatalf("expected AvailableBalance=10, got %s", plan.AfterMerchant.AvailableBalance)
	}
	if !plan.AfterMerchant.FixedReserveBalance.Equal(decimal.RequireFromString("50.00")) {
		t.Fatalf("expected FixedReserveBalance=50, got %s", plan.AfterMerchant.FixedReserveBalance)
	}
	if !plan.AfterMerchant.AdvanceBalance.IsZero() {
		t.Fatalf("expected AdvanceBalance=0, got %s", plan.AfterMerchant.AdvanceBalance)
	}
}

// TestPlanPoolReleaseWithWaterfall 验证待结算池与滚动保证金池到期释放至可用余额并执行三级瀑布且借贷恒等。
func TestPlanPoolReleaseWithWaterfall(t *testing.T) {
	cases := []struct {
		name       string
		bizType    string
		sourcePool int64
	}{
		{name: "pending_release", bizType: kernel.BizSettleRelease, sourcePool: kernel.PoolPending},
		{name: "rolling_reserve_release", bizType: kernel.BizReserveRelease, sourcePool: kernel.PoolRollingReserve},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			merchantAcc := kernel.AccountState{
				ID:                    21,
				OwnerType:             kernel.OwnerMerchant,
				OwnerID:               200,
				Currency:              "BRL",
				Status:                kernel.AccountStatusNormal,
				PendingBalance:        decimal.RequireFromString("80.00"),
				RollingReserveBalance: decimal.RequireFromString("80.00"),
			}
			clearingAcc := kernel.AccountState{ID: 22, OwnerType: kernel.OwnerPlatform, Currency: "BRL", Status: kernel.AccountStatusNormal}
			advanceAcc := kernel.AccountState{ID: 23, OwnerType: kernel.OwnerPlatform, Currency: "BRL", Status: kernel.AccountStatusNormal}

			plan, err := kernel.PlanPoolReleaseWithWaterfall(kernel.PoolReleaseInput{
				BizType:         tc.bizType,
				BizNo:           "REL2612120001",
				SourcePool:      tc.sourcePool,
				ReleaseAmount:   decimal.RequireFromString("80.00"),
				MerchantAccount: merchantAcc,
				ClearingAccount: clearingAcc,
				AdvanceAccount:  advanceAcc,
				Policy:          kernel.DefaultPolicy(),
				PendingDeducts: []kernel.PendingDeductSnapshot{
					{ID: 9, DeductNo: "PD009", RemainAmount: decimal.RequireFromString("30.00")},
				},
			})
			if err != nil {
				t.Fatalf("PlanPoolReleaseWithWaterfall failed: %v", err)
			}
			if err := kernel.VerifyBalanced(plan.Entries); err != nil {
				t.Fatalf("entries not balanced: %v", err)
			}
			if !plan.PendingDeductTotal.Equal(decimal.RequireFromString("30.00")) {
				t.Fatalf("expected PendingDeductTotal=30, got %s", plan.PendingDeductTotal)
			}
			if !plan.AfterMerchant.AvailableBalance.Equal(decimal.RequireFromString("50.00")) {
				t.Fatalf("expected AvailableBalance=50, got %s", plan.AfterMerchant.AvailableBalance)
			}
			if !plan.AfterMerchant.PoolBalance(tc.sourcePool).IsZero() {
				t.Fatalf("expected source pool balance=0, got %s", plan.AfterMerchant.PoolBalance(tc.sourcePool))
			}
		})
	}
}

// TestPlanDisputeReverse 验证拒付胜诉/撤销冲回计划准确退还商户可用余额并保持复式记账恒等。
func TestPlanDisputeReverse(t *testing.T) {
	merchantAcc := kernel.AccountState{
		ID:               31,
		OwnerType:        kernel.OwnerMerchant,
		OwnerID:          300,
		Currency:         "EUR",
		Status:           kernel.AccountStatusNormal,
		AvailableBalance: decimal.RequireFromString("12.50"),
	}
	clearingAcc := kernel.AccountState{
		ID:               32,
		OwnerType:        kernel.OwnerPlatform,
		Currency:         "EUR",
		Status:           kernel.AccountStatusNormal,
		AvailableBalance: decimal.RequireFromString("500.00"),
	}

	plan, err := kernel.PlanDisputeReverse(kernel.DisputeReverseInput{
		BizNo:           "CB2612120001",
		PrincipalAmount: decimal.RequireFromString("87.50"),
		MerchantAccount: merchantAcc,
		ClearingAccount: clearingAcc,
	})
	if err != nil {
		t.Fatalf("PlanDisputeReverse failed: %v", err)
	}
	if err := kernel.VerifyBalanced(plan.Entries); err != nil {
		t.Fatalf("entries not balanced: %v", err)
	}
	if !plan.AfterMerchant.AvailableBalance.Equal(decimal.RequireFromString("100.00")) {
		t.Fatalf("expected AvailableBalance=100, got %s", plan.AfterMerchant.AvailableBalance)
	}
}
