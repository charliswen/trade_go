package ledger_test

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/app/ledger/kernel"
)

// TestPendingDeductFeeVsPrincipalSubjectRouting 验证待补扣回款科目归属：
// 费用类欠款（source_type=2/3/5/6）必须贷记入 PLATFORM_FEE，本金类欠款（source_type=1/4）贷记入 PLATFORM_CLEARING，且总账严格守恒。
func TestPendingDeductFeeVsPrincipalSubjectRouting(t *testing.T) {
	merchant := kernel.AccountState{
		ID: 10, OwnerType: kernel.OwnerMerchant, OwnerID: 101, AccountSubType: kernel.SubTypeMain, Currency: "USD",
		Status: kernel.AccountStatusNormal, AvailableBalance: decimal.RequireFromString("500.00"),
	}
	clearing := kernel.AccountState{
		ID: 1, OwnerType: kernel.OwnerPlatform, OwnerID: 0, AccountSubType: kernel.SubTypePlatformClearing, Currency: "USD",
		Status: kernel.AccountStatusNormal,
	}
	feeAcc := kernel.AccountState{
		ID: 2, OwnerType: kernel.OwnerPlatform, OwnerID: 0, AccountSubType: kernel.SubTypePlatformFee, Currency: "USD",
		Status: kernel.AccountStatusNormal,
	}
	advAcc := kernel.AccountState{
		ID: 3, OwnerType: kernel.OwnerPlatform, OwnerID: 0, AccountSubType: kernel.SubTypePlatformAdvance, Currency: "USD",
		Status: kernel.AccountStatusNormal,
	}

	// 1. 瀑布自动抵扣：1 笔拒付处理费欠款(source_type=5, 30 USD) + 1 笔退款本金欠款(source_type=1, 40 USD)
	plan, err := kernel.PlanPayinCredit(kernel.PayinCreditInput{
		OrderNo:         "PI-P1B-001",
		Currency:        "USD",
		OrderAmount:     decimal.RequireFromString("100.00"),
		MerchantFee:     decimal.RequireFromString("5.00"),
		Now:             time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC),
		MerchantAccount: merchant,
		ClearingAccount: clearing,
		FeeAccount:      feeAcc,
		AdvanceAccount:  advAcc,
		Policy:          kernel.DefaultPolicy(),
		PendingDeducts: []kernel.PendingDeductSnapshot{
			{ID: 1, DeductNo: "PD-FEE-1", SourceType: 5, RemainAmount: decimal.RequireFromString("30.00")},
			{ID: 2, DeductNo: "PD-PRIN-1", SourceType: 1, RemainAmount: decimal.RequireFromString("40.00")},
		},
	})
	if err != nil {
		t.Fatalf("PlanPayinCredit: %v", err)
	}
	// PLATFORM_FEE 应增加 5(交易费) + 30(拒付费欠款回款) = 35
	if got := plan.Deltas[feeAcc.ID].AvailableDelta; !got.Equal(decimal.RequireFromString("35.000000")) {
		t.Fatalf("expected PLATFORM_FEE delta=35, got %s", got)
	}
	// PLATFORM_CLEARING 应变动 -100(代收应收) + 40(本金欠款回款) = -60
	if got := plan.Deltas[clearing.ID].AvailableDelta; !got.Equal(decimal.RequireFromString("-60.000000")) {
		t.Fatalf("expected PLATFORM_CLEARING delta=-60, got %s", got)
	}

	// 2. 主动追缴单笔预拒付费欠款（source_type=3）必须贷记 PLATFORM_FEE
	cPlan, err := kernel.PlanPendingDeductCollect(kernel.PendingDeductCollectInput{
		DeductNo:        "PD-PRE-FEE",
		SourceType:      3,
		CollectAmount:   decimal.RequireFromString("25.00"),
		MerchantAccount: merchant,
		ClearingAccount: clearing,
		FeeAccount:      feeAcc,
	})
	if err != nil {
		t.Fatalf("PlanPendingDeductCollect: %v", err)
	}
	if !cPlan.Deltas[feeAcc.ID].AvailableDelta.Equal(decimal.RequireFromString("25.000000")) {
		t.Fatalf("fee collect must credit PLATFORM_FEE +25, got %+v", cPlan.Deltas)
	}
	if cPlan.Deltas[clearing.ID] != nil {
		t.Fatalf("fee collect must not touch PLATFORM_CLEARING, got %+v", cPlan.Deltas[clearing.ID])
	}
}
