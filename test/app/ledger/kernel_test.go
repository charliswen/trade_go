package ledger_test

import (
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/ledger/kernel"
)

func baseAccounts() (merchant, clearing, fee, advance kernel.AccountState) {
	merchant = kernel.AccountState{
		ID:             101,
		AccountNo:      "ACC1_1001_MAIN_USD",
		OwnerType:      kernel.OwnerMerchant,
		OwnerID:        1001,
		AccountSubType: kernel.SubTypeMain,
		Currency:       "USD",
		Status:         kernel.AccountStatusNormal,
	}
	clearing = kernel.AccountState{
		ID:             1,
		AccountNo:      "ACC3_0_PLATFORM_CLEARING_USD",
		OwnerType:      kernel.OwnerPlatform,
		OwnerID:        0,
		AccountSubType: kernel.SubTypePlatformClearing,
		Currency:       "USD",
		Status:         kernel.AccountStatusNormal,
	}
	fee = kernel.AccountState{
		ID:             2,
		AccountNo:      "ACC3_0_PLATFORM_FEE_USD",
		OwnerType:      kernel.OwnerPlatform,
		OwnerID:        0,
		AccountSubType: kernel.SubTypePlatformFee,
		Currency:       "USD",
		Status:         kernel.AccountStatusNormal,
	}
	advance = kernel.AccountState{
		ID:             3,
		AccountNo:      "ACC3_0_PLATFORM_ADVANCE_USD",
		OwnerType:      kernel.OwnerPlatform,
		OwnerID:        0,
		AccountSubType: kernel.SubTypePlatformAdvance,
		Currency:       "USD",
		Status:         kernel.AccountStatusNormal,
	}
	return
}

// TestPlanPayinCreditTNWithRollingReserveCap 验证 T+N 代收入账与滚动保证金封顶公式：
// 订单 1000、手续费 30、滚保率 10%、当前滚保 450、上限 500 -> 本次仅计提 50，剩余 920 入 pending 池且借贷严格平衡。
func TestPlanPayinCreditTNWithRollingReserveCap(t *testing.T) {
	merchant, clearing, fee, advance := baseAccounts()
	merchant.RollingReserveBalance = decimal.NewFromInt(450)

	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	plan, err := kernel.PlanPayinCredit(kernel.PayinCreditInput{
		OrderNo:         "PI2612020001",
		Currency:        "USD",
		OrderAmount:     decimal.NewFromInt(1000),
		MerchantFee:     decimal.NewFromInt(30),
		Now:             now,
		MerchantAccount: merchant,
		ClearingAccount: clearing,
		FeeAccount:      fee,
		AdvanceAccount:  advance,
		Policy: kernel.PolicySnapshot{
			SettleCycleType:       kernel.SettleCycleDN,
			SettleDays:            3,
			RollingReserveEnabled: true,
			RollingReserveRate:    decimal.RequireFromString("0.10"),
			RollingReserveDays:    90,
			RollingReserveCap:     decimal.NewFromInt(500),
		},
	})
	if err != nil {
		t.Fatalf("PlanPayinCredit failed: %v", err)
	}
	if !plan.SettleToPending {
		t.Fatal("expected T+N order to settle to pending pool")
	}
	if plan.RollingReserveAmount.StringFixed(2) != "50.00" {
		t.Fatalf("expected capped rolling reserve 50.00, got %s", plan.RollingReserveAmount)
	}
	if plan.NetCreditAmount.StringFixed(2) != "920.00" {
		t.Fatalf("expected net pending credit 920.00, got %s", plan.NetCreditAmount)
	}
	if plan.AfterMerchant.PendingBalance.StringFixed(2) != "920.00" || plan.AfterMerchant.RollingReserveBalance.StringFixed(2) != "500.00" {
		t.Fatalf("unexpected after merchant balances: %+v", plan.AfterMerchant)
	}
	if err := kernel.VerifyBalanced(plan.Entries); err != nil {
		t.Fatalf("entries unbalanced: %v", err)
	}
}

// TestPlanPayinCreditT0ThreeStageWaterfall 验证 T+0 实时入账三级自动抵扣瀑布优先级：
// 净入账 100 -> 1. 待补扣 FIFO 扣 35 -> 2. 预支 FIFO 归还 25 -> 3. 定额保证金缺口补足 20 -> 剩余 20 留存可用池。
func TestPlanPayinCreditT0ThreeStageWaterfall(t *testing.T) {
	merchant, clearing, fee, advance := baseAccounts()
	merchant.AvailableBalance = decimal.NewFromInt(10)
	merchant.AdvanceBalance = decimal.NewFromInt(25)
	merchant.FixedReserveBalance = decimal.NewFromInt(80)

	plan, err := kernel.PlanPayinCredit(kernel.PayinCreditInput{
		OrderNo:         "PI2612020002",
		Currency:        "USD",
		OrderAmount:     decimal.NewFromInt(105),
		MerchantFee:     decimal.NewFromInt(5),
		Now:             time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC),
		MerchantAccount: merchant,
		ClearingAccount: clearing,
		FeeAccount:      fee,
		AdvanceAccount:  advance,
		Policy: kernel.PolicySnapshot{
			SettleCycleType:      kernel.SettleCycleReal,
			AdvanceAutoRepay:     true,
			FixedReserveAutoFill: true,
			FixedReserveTarget:   decimal.NewFromInt(100),
		},
		PendingDeducts: []kernel.PendingDeductSnapshot{
			{ID: 1, DeductNo: "PD001", RemainAmount: decimal.NewFromInt(20)},
			{ID: 2, DeductNo: "PD002", RemainAmount: decimal.NewFromInt(15)},
		},
		OpenAdvances: []kernel.AdvanceSnapshot{
			{ID: 10, AdvanceNo: "ADV001", RemainAmount: decimal.NewFromInt(25)},
		},
	})
	if err != nil {
		t.Fatalf("PlanPayinCredit T+0 waterfall failed: %v", err)
	}
	if plan.PendingDeductTotal.StringFixed(2) != "35.00" || len(plan.PendingDeductApplies) != 2 {
		t.Fatalf("unexpected pending deducts: total=%s applies=%+v", plan.PendingDeductTotal, plan.PendingDeductApplies)
	}
	if plan.AdvanceRepaidTotal.StringFixed(2) != "25.00" || !plan.AfterMerchant.AdvanceBalance.IsZero() {
		t.Fatalf("unexpected advance repay: total=%s after_adv=%s", plan.AdvanceRepaidTotal, plan.AfterMerchant.AdvanceBalance)
	}
	if plan.FixedReserveFilled.StringFixed(2) != "20.00" || plan.AfterMerchant.FixedReserveBalance.StringFixed(2) != "100.00" {
		t.Fatalf("unexpected fixed reserve fill: filled=%s after=%s", plan.FixedReserveFilled, plan.AfterMerchant.FixedReserveBalance)
	}
	// 原有可用 10 + 本次瀑布后净余 20 = 30
	if plan.AfterMerchant.AvailableBalance.StringFixed(2) != "30.00" {
		t.Fatalf("expected final available 30.00, got %s", plan.AfterMerchant.AvailableBalance)
	}
	if err := kernel.VerifyBalanced(plan.Entries); err != nil {
		t.Fatalf("waterfall entries unbalanced: %v", err)
	}
}

// TestPlanPayoutFreezeAndSettleLifecycle 验证代付预冻结、终态成功拆分手续费、两段式部分成功结算以及 UNKNOWN 强制拒绝红线。
func TestPlanPayoutFreezeAndSettleLifecycle(t *testing.T) {
	merchant, clearing, fee, _ := baseAccounts()
	merchant.AvailableBalance = decimal.NewFromInt(200)

	// 1. 余额不足应被拒绝
	if _, err := kernel.PlanPayoutFreeze(kernel.PayoutFreezeInput{
		OrderNo: "PO_OVER", Currency: "USD", FreezeAmount: decimal.NewFromInt(201), MerchantAccount: merchant,
	}); !errors.Is(err, kernel.ErrInsufficientBalance) {
		t.Fatalf("expected ErrInsufficientBalance, got %v", err)
	}

	// 2. 冻结出金状态账户应被拒绝
	frozenOut := merchant
	frozenOut.Status = kernel.AccountStatusFreezeOut
	if _, err := kernel.PlanPayoutFreeze(kernel.PayoutFreezeInput{
		OrderNo: "PO_RESTRICTED", Currency: "USD", FreezeAmount: decimal.NewFromInt(50), MerchantAccount: frozenOut,
	}); !errors.Is(err, kernel.ErrAccountRestricted) {
		t.Fatalf("expected ErrAccountRestricted, got %v", err)
	}

	// 3. 正常预冻结 102（含本金 100 + 外扣手续费 2）
	fzPlan, err := kernel.PlanPayoutFreeze(kernel.PayoutFreezeInput{
		OrderNo: "PO001", Currency: "USD", FreezeAmount: decimal.NewFromInt(102), MerchantAccount: merchant,
	})
	if err != nil {
		t.Fatalf("PlanPayoutFreeze failed: %v", err)
	}
	if fzPlan.AfterMerchant.AvailableBalance.StringFixed(2) != "98.00" || fzPlan.AfterMerchant.FrozenBalance.StringFixed(2) != "102.00" {
		t.Fatalf("unexpected post-freeze balances: %+v", fzPlan.AfterMerchant)
	}

	fzRec := kernel.FreezeSnapshot{
		ID: 1, FreezeNo: "FZ001",
		FreezeAmount: decimal.NewFromInt(102), RemainAmount: decimal.NewFromInt(102),
		Status: kernel.FreezeStatusActive,
	}

	// 4. UNKNOWN 态必须强制拒绝，严禁解冻或退回余额
	if _, err := kernel.PlanPayoutSettle(kernel.PayoutSettleInput{
		OrderNo: "PO001", Currency: "USD", Outcome: "UNKNOWN", UnfreezeAmount: decimal.NewFromInt(102),
		MerchantAccount: fzPlan.AfterMerchant, ClearingAccount: clearing, FeeAccount: fee, Freeze: fzRec,
	}); !errors.Is(err, kernel.ErrUnknownOutcomeDeny) {
		t.Fatalf("expected ErrUnknownOutcomeDeny for UNKNOWN outcome, got %v", err)
	}

	// 5. 部分成功第一段：实扣 62（本金 60 + 手续费 2），剩余 40 保持冻结待确认退回
	part1, err := kernel.PlanPayoutSettle(kernel.PayoutSettleInput{
		OrderNo: "PO001", Currency: "USD", Outcome: "PARTIAL_SUCCESS",
		DeductAmount: decimal.NewFromInt(62), MerchantFee: decimal.NewFromInt(2),
		MerchantAccount: fzPlan.AfterMerchant, ClearingAccount: clearing, FeeAccount: fee, Freeze: fzRec,
	})
	if err != nil {
		t.Fatalf("PARTIAL_SUCCESS step 1 failed: %v", err)
	}
	if part1.NewFreezeStatus != kernel.FreezeStatusPartial || part1.NewRemain.StringFixed(2) != "40.00" {
		t.Fatalf("unexpected partial step 1 status=%d remain=%s", part1.NewFreezeStatus, part1.NewRemain)
	}

	// 6. 部分成功第二段：确认上游退回后解冻 40 回可用，冻结台账进入混合完结（Status=5）
	fzRec.DeductedAmount = part1.NewDeducted
	fzRec.RemainAmount = part1.NewRemain
	fzRec.Status = part1.NewFreezeStatus
	part2, err := kernel.PlanPayoutSettle(kernel.PayoutSettleInput{
		OrderNo: "PO001", Currency: "USD", Outcome: "PARTIAL_SUCCESS",
		UnfreezeAmount:  decimal.NewFromInt(40),
		MerchantAccount: part1.AfterMerchant, ClearingAccount: clearing, FeeAccount: fee, Freeze: fzRec,
	})
	if err != nil {
		t.Fatalf("PARTIAL_SUCCESS step 2 failed: %v", err)
	}
	if part2.NewFreezeStatus != kernel.FreezeStatusMixedComplete || !part2.NewRemain.IsZero() {
		t.Fatalf("expected mixed complete status=5 remain=0, got status=%d remain=%s", part2.NewFreezeStatus, part2.NewRemain)
	}
	if part2.AfterMerchant.AvailableBalance.StringFixed(2) != "138.00" || !part2.AfterMerchant.FrozenBalance.IsZero() {
		t.Fatalf("unexpected final merchant balances: %+v", part2.AfterMerchant)
	}
}

// TestPlanDisputeDeductWithPendingShortfall 验证退款/拒付扣款在余额不足时的部分实扣与待补扣缺口拆分。
func TestPlanDisputeDeductWithPendingShortfall(t *testing.T) {
	merchant, clearing, fee, _ := baseAccounts()
	merchant.AvailableBalance = decimal.NewFromInt(50)

	// 应扣本金 40 + 争议费 15 = 55，可用仅 50 -> 实扣本金 40 + 争议费 10，缺口 5 进入待补扣队列
	plan, err := kernel.PlanDisputeDeduct(kernel.DisputeDeductInput{
		BizNo: "CB001", Currency: "USD",
		PrincipalAmount:    decimal.NewFromInt(40),
		FeeAmount:          decimal.NewFromInt(15),
		AllowPendingDeduct: true,
		MerchantAccount:    merchant,
		ClearingAccount:    clearing,
		FeeAccount:         fee,
	})
	if err != nil {
		t.Fatalf("PlanDisputeDeduct failed: %v", err)
	}
	if plan.DeductedPrincipal.StringFixed(2) != "40.00" || plan.DeductedFee.StringFixed(2) != "10.00" || plan.PendingShortfall.StringFixed(2) != "5.00" {
		t.Fatalf("unexpected dispute deduct split: %+v", plan)
	}
	if !plan.AfterMerchant.AvailableBalance.IsZero() {
		t.Fatalf("expected merchant available drained to 0, got %s", plan.AfterMerchant.AvailableBalance)
	}
	if err := kernel.VerifyBalanced(plan.Entries); err != nil {
		t.Fatalf("dispute entries unbalanced: %v", err)
	}
}
