package ledger_test

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"

	"trade_go/app/ledger/kernel"
)

// TestCalcWithdrawQuote 验证提现手续费与汇率上浮精算公式：
// 支持单笔固定、比例+固定以及跨币种汇率加点（DECIMAL(18,8)），并拦截手续费大于等于申请金额的非法配置。
func TestCalcWithdrawQuote(t *testing.T) {
	// 场景 1：USDT 同币种比例+固定手续费（1000 * 0.5% + 2 = 7，净出金 993）
	sameRes, err := kernel.CalcWithdrawQuote(kernel.WithdrawQuoteInput{
		Currency:       "USDT",
		PayoutCurrency: "USDT",
		ApplyAmount:    decimal.NewFromInt(1000),
		FeeType:        kernel.WithdrawFeeRateFixed,
		FeeRate:        decimal.RequireFromString("0.005"),
		FeeFixed:       decimal.NewFromInt(2),
	})
	if err != nil {
		t.Fatalf("CalcWithdrawQuote same-ccy failed: %v", err)
	}
	if sameRes.FeeAmount.StringFixed(2) != "7.00" || sameRes.NetAmount.StringFixed(2) != "993.00" || sameRes.PayoutAmount.StringFixed(2) != "993.00" {
		t.Fatalf("unexpected same-ccy quote: %+v", sameRes)
	}

	// 场景 2：MYR -> USDT 跨币种汇率上浮（apply=1000, fee=10 -> net=990；base=0.22, markup=0.01 -> exec=0.22220000 -> payout=219.978000）
	fxRes, err := kernel.CalcWithdrawQuote(kernel.WithdrawQuoteInput{
		Currency:       "MYR",
		PayoutCurrency: "USDT",
		ApplyAmount:    decimal.NewFromInt(1000),
		BaseFxRate:     decimal.RequireFromString("0.22"),
		FxMarkupRate:   decimal.RequireFromString("0.01"),
		FeeType:        kernel.WithdrawFeeFixed,
		FeeFixed:       decimal.NewFromInt(10),
	})
	if err != nil {
		t.Fatalf("CalcWithdrawQuote cross-ccy failed: %v", err)
	}
	if fxRes.ExecRate.StringFixed(4) != "0.2222" || fxRes.PayoutAmount.StringFixed(6) != "219.978000" {
		t.Fatalf("unexpected cross-ccy quote: %+v", fxRes)
	}

	// 场景 3：手续费 >= 申请金额必须报错拒绝
	if _, err := kernel.CalcWithdrawQuote(kernel.WithdrawQuoteInput{
		Currency:    "USD",
		ApplyAmount: decimal.NewFromInt(10),
		FeeType:     kernel.WithdrawFeeFixed,
		FeeFixed:    decimal.NewFromInt(10),
	}); !errors.Is(err, kernel.ErrInvalidAmount) {
		t.Fatalf("expected ErrInvalidAmount for excessive fee, got %v", err)
	}
}

// TestDepositAndWithdrawLifecycle 验证内充入账、提现预冻结、打款确认拆分手续费与驳回解冻全链路复式平衡。
func TestDepositAndWithdrawLifecycle(t *testing.T) {
	merchant, clearing, fee, _ := baseAccounts()
	merchant.Status = kernel.AccountStatusFreezeOut // 只进不出仍允许内充

	// 1. 内充入账 +500
	depPlan, err := kernel.PlanDepositCredit(kernel.DepositCreditInput{
		DepositNo:       "DP2612070001",
		CreditAmount:    decimal.NewFromInt(500),
		MerchantAccount: merchant,
		ClearingAccount: clearing,
	})
	if err != nil {
		t.Fatalf("PlanDepositCredit failed: %v", err)
	}
	if depPlan.AfterPrimary.AvailableBalance.StringFixed(2) != "500.00" {
		t.Fatalf("expected 500.00 available, got %s", depPlan.AfterPrimary.AvailableBalance)
	}
	if err := kernel.VerifyBalanced(depPlan.Entries); err != nil {
		t.Fatalf("deposit entries unbalanced: %v", err)
	}

	// 只进不出状态下不允许发起提现
	if _, err := kernel.PlanWithdrawFreeze(kernel.WithdrawFreezeInput{
		WithdrawNo:      "WD_FAIL",
		ApplyAmount:     decimal.NewFromInt(100),
		MerchantAccount: depPlan.AfterPrimary,
	}); !errors.Is(err, kernel.ErrAccountRestricted) {
		t.Fatalf("expected ErrAccountRestricted for FreezeOut withdraw, got %v", err)
	}

	// 恢复正常状态并冻结 200
	merchant = depPlan.AfterPrimary
	merchant.Status = kernel.AccountStatusNormal
	frzPlan, err := kernel.PlanWithdrawFreeze(kernel.WithdrawFreezeInput{
		WithdrawNo:      "WD2612070001",
		ApplyAmount:     decimal.NewFromInt(200),
		MerchantAccount: merchant,
	})
	if err != nil {
		t.Fatalf("PlanWithdrawFreeze failed: %v", err)
	}
	if frzPlan.AfterPrimary.AvailableBalance.StringFixed(2) != "300.00" || frzPlan.AfterPrimary.FrozenBalance.StringFixed(2) != "200.00" {
		t.Fatalf("unexpected post-freeze balances: %+v", frzPlan.AfterPrimary)
	}

	// 2. 打款完成：实扣 200（净出金 195 入清算户，5 入 PLATFORM_FEE）
	compPlan, err := kernel.PlanWithdrawComplete(kernel.WithdrawCompleteInput{
		WithdrawNo:      "WD2612070001",
		ApplyAmount:     decimal.NewFromInt(200),
		FeeAmount:       decimal.NewFromInt(5),
		MerchantAccount: frzPlan.AfterPrimary,
		ClearingAccount: clearing,
		FeeAccount:      fee,
	})
	if err != nil {
		t.Fatalf("PlanWithdrawComplete failed: %v", err)
	}
	if !compPlan.AfterPrimary.FrozenBalance.IsZero() {
		t.Fatalf("expected zero frozen balance after complete, got %s", compPlan.AfterPrimary.FrozenBalance)
	}
	if err := kernel.VerifyBalanced(compPlan.Entries); err != nil {
		t.Fatalf("withdraw complete entries unbalanced: %v", err)
	}

	// 3. 驳回解冻路径（frozen 200 -> available +200）
	unfrzPlan, err := kernel.PlanWithdrawUnfreeze(kernel.WithdrawUnfreezeInput{
		WithdrawNo:      "WD2612070002",
		UnfreezeAmount:  decimal.NewFromInt(200),
		MerchantAccount: frzPlan.AfterPrimary,
	})
	if err != nil {
		t.Fatalf("PlanWithdrawUnfreeze failed: %v", err)
	}
	if unfrzPlan.AfterPrimary.AvailableBalance.StringFixed(2) != "500.00" || !unfrzPlan.AfterPrimary.FrozenBalance.IsZero() {
		t.Fatalf("unexpected post-unfreeze balances: %+v", unfrzPlan.AfterPrimary)
	}
}

// TestPlanManualAdjustMakerCheckerAndPools 验证人工调账强制双人复核（禁止同账号审批）、禁止负余额与预支池联动平衡。
func TestPlanManualAdjustMakerCheckerAndPools(t *testing.T) {
	merchant, clearing, _, advance := baseAccounts()
	merchant.AvailableBalance = decimal.NewFromInt(100)

	// 1. 发起人与审核人相同必须被拒绝
	if _, err := kernel.PlanManualAdjust(kernel.ManualAdjustInput{
		AdjustNo:        "AD2612070001",
		PoolType:        kernel.PoolAvailable,
		Direction:       kernel.DirCredit,
		Amount:          decimal.NewFromInt(50),
		ApplicantID:     10,
		ReviewerID:      10,
		TargetAccount:   merchant,
		ClearingAccount: clearing,
		AdvanceAccount:  advance,
	}); !errors.Is(err, kernel.ErrSelfApprovalDeny) {
		t.Fatalf("expected ErrSelfApprovalDeny for self approval, got %v", err)
	}

	// 2. 调减超出可用余额必须拒绝
	if _, err := kernel.PlanManualAdjust(kernel.ManualAdjustInput{
		AdjustNo:        "AD2612070002",
		PoolType:        kernel.PoolAvailable,
		Direction:       kernel.DirDebit,
		Amount:          decimal.NewFromInt(150),
		ApplicantID:     10,
		ReviewerID:      11,
		TargetAccount:   merchant,
		ClearingAccount: clearing,
		AdvanceAccount:  advance,
	}); !errors.Is(err, kernel.ErrInsufficientBalance) {
		t.Fatalf("expected ErrInsufficientBalance for overdraft debit, got %v", err)
	}

	// 3. 人工预支池调增必须同时增加可用与预支负债并守恒
	advPlan, err := kernel.PlanManualAdjust(kernel.ManualAdjustInput{
		AdjustNo:        "AD2612070003",
		PoolType:        kernel.PoolAdvance,
		Direction:       kernel.DirCredit,
		Amount:          decimal.NewFromInt(80),
		ApplicantID:     10,
		ReviewerID:      12,
		TargetAccount:   merchant,
		ClearingAccount: clearing,
		AdvanceAccount:  advance,
	})
	if err != nil {
		t.Fatalf("PlanManualAdjust advance credit failed: %v", err)
	}
	if advPlan.AfterPrimary.AvailableBalance.StringFixed(2) != "180.00" || advPlan.AfterPrimary.AdvanceBalance.StringFixed(2) != "80.00" {
		t.Fatalf("unexpected post-adjust balances: %+v", advPlan.AfterPrimary)
	}
	if err := kernel.VerifyBalanced(advPlan.Entries); err != nil {
		t.Fatalf("adjust advance entries unbalanced: %v", err)
	}
}

// TestReserveAdvanceFreezeAndTransferOps 验证定额保证金划转/释放、预支额度控制、人工冻结/解冻与商户同币种互转守恒。
func TestReserveAdvanceFreezeAndTransferOps(t *testing.T) {
	merchant, _, _, advance := baseAccounts()
	merchant.AvailableBalance = decimal.NewFromInt(400)

	// 1. 定额保证金划转 100 与释放 40
	holdRes, err := kernel.PlanFixedReserveOp(kernel.FixedReserveOpInput{
		ReserveNo:       "RS2612070001",
		Action:          1,
		Amount:          decimal.NewFromInt(100),
		MerchantAccount: merchant,
	})
	if err != nil {
		t.Fatalf("PlanFixedReserveOp hold failed: %v", err)
	}
	relRes, err := kernel.PlanFixedReserveOp(kernel.FixedReserveOpInput{
		ReserveNo:       "RS2612070002",
		Action:          2,
		Amount:          decimal.NewFromInt(40),
		MerchantAccount: holdRes.AfterPrimary,
	})
	if err != nil {
		t.Fatalf("PlanFixedReserveOp release failed: %v", err)
	}
	if relRes.AfterPrimary.AvailableBalance.StringFixed(2) != "340.00" || relRes.AfterPrimary.FixedReserveBalance.StringFixed(2) != "60.00" {
		t.Fatalf("unexpected reserve balances: %+v", relRes.AfterPrimary)
	}

	// 2. 预支未开启拒绝 + 超限拒绝 + 正常发放
	if _, err := kernel.PlanAdvanceGrant(kernel.AdvanceGrantInput{
		AdvanceNo:       "AV1",
		Amount:          decimal.NewFromInt(50),
		Policy:          kernel.PolicySnapshot{AdvanceEnabled: false},
		MerchantAccount: relRes.AfterPrimary,
		AdvanceAccount:  advance,
	}); !errors.Is(err, kernel.ErrAdvanceDisabled) {
		t.Fatalf("expected ErrAdvanceDisabled, got %v", err)
	}
	if _, err := kernel.PlanAdvanceGrant(kernel.AdvanceGrantInput{
		AdvanceNo:       "AV2",
		Amount:          decimal.NewFromInt(500),
		Policy:          kernel.PolicySnapshot{AdvanceEnabled: true, AdvanceLimit: decimal.NewFromInt(300)},
		MerchantAccount: relRes.AfterPrimary,
		AdvanceAccount:  advance,
	}); !errors.Is(err, kernel.ErrAdvanceLimitExceed) {
		t.Fatalf("expected ErrAdvanceLimitExceed, got %v", err)
	}
	advGrant, err := kernel.PlanAdvanceGrant(kernel.AdvanceGrantInput{
		AdvanceNo:       "AV3",
		Amount:          decimal.NewFromInt(150),
		Policy:          kernel.PolicySnapshot{AdvanceEnabled: true, AdvanceLimit: decimal.NewFromInt(300)},
		MerchantAccount: relRes.AfterPrimary,
		AdvanceAccount:  advance,
	})
	if err != nil {
		t.Fatalf("PlanAdvanceGrant failed: %v", err)
	}
	if advGrant.AfterPrimary.AvailableBalance.StringFixed(2) != "490.00" || advGrant.AfterPrimary.AdvanceBalance.StringFixed(2) != "150.00" {
		t.Fatalf("unexpected after advance balances: %+v", advGrant.AfterPrimary)
	}

	// 3. 人工冻结与解冻
	frzOp, err := kernel.PlanManualFreezeOp(kernel.ManualFreezeOpInput{
		FreezeNo:        "FZ2612070001",
		Action:          1,
		Amount:          decimal.NewFromInt(90),
		MerchantAccount: advGrant.AfterPrimary,
	})
	if err != nil {
		t.Fatalf("PlanManualFreezeOp freeze failed: %v", err)
	}
	if frzOp.AfterPrimary.AvailableBalance.StringFixed(2) != "400.00" || frzOp.AfterPrimary.FrozenBalance.StringFixed(2) != "90.00" {
		t.Fatalf("unexpected freeze balances: %+v", frzOp.AfterPrimary)
	}
	unfrzOp, err := kernel.PlanManualFreezeOp(kernel.ManualFreezeOpInput{
		FreezeNo:        "FZ2612070001",
		Action:          2,
		Amount:          decimal.NewFromInt(90),
		MerchantAccount: frzOp.AfterPrimary,
	})
	if err != nil {
		t.Fatalf("PlanManualFreezeOp unfreeze failed: %v", err)
	}
	if unfrzOp.AfterPrimary.AvailableBalance.StringFixed(2) != "490.00" || !unfrzOp.AfterPrimary.FrozenBalance.IsZero() {
		t.Fatalf("unexpected unfreeze balances: %+v", unfrzOp.AfterPrimary)
	}

	// 4. 商户同币种互转（含跨币种拦截、同户拦截及接收方 FreezeOut 允许）
	peer := kernel.AccountState{
		ID:             102,
		AccountNo:      "ACC1_1002_MAIN_USD",
		OwnerType:      kernel.OwnerMerchant,
		OwnerID:        1002,
		AccountSubType: kernel.SubTypeMain,
		Currency:       "USD",
		Status:         kernel.AccountStatusFreezeOut,
	}
	trPlan, err := kernel.PlanMerchantTransfer(kernel.MerchantTransferInput{
		TransferNo:  "TR2612070001",
		Amount:      decimal.NewFromInt(190),
		FromAccount: unfrzOp.AfterPrimary,
		ToAccount:   peer,
	})
	if err != nil {
		t.Fatalf("PlanMerchantTransfer failed: %v", err)
	}
	if trPlan.AfterPrimary.AvailableBalance.StringFixed(2) != "300.00" || trPlan.AfterCounter.AvailableBalance.StringFixed(2) != "190.00" {
		t.Fatalf("unexpected transfer balances: primary=%+v counter=%+v", trPlan.AfterPrimary, trPlan.AfterCounter)
	}
	if err := kernel.VerifyBalanced(trPlan.Entries); err != nil {
		t.Fatalf("transfer entries unbalanced: %v", err)
	}

	peerEUR := peer
	peerEUR.ID = 103
	peerEUR.Currency = "EUR"
	if _, err := kernel.PlanMerchantTransfer(kernel.MerchantTransferInput{
		TransferNo:  "TR_ERR_CCY",
		Amount:      decimal.NewFromInt(10),
		FromAccount: unfrzOp.AfterPrimary,
		ToAccount:   peerEUR,
	}); !errors.Is(err, kernel.ErrCurrencyMismatch) {
		t.Fatalf("expected ErrCurrencyMismatch, got %v", err)
	}
	if _, err := kernel.PlanMerchantTransfer(kernel.MerchantTransferInput{
		TransferNo:  "TR_ERR_SAME",
		Amount:      decimal.NewFromInt(10),
		FromAccount: unfrzOp.AfterPrimary,
		ToAccount:   unfrzOp.AfterPrimary,
	}); !errors.Is(err, kernel.ErrSameAccountTransfer) {
		t.Fatalf("expected ErrSameAccountTransfer, got %v", err)
	}
}
