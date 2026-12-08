package kernel

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"trade_go/pkg/money"
)

// ValidateMakerChecker 强制校验人工调账审批人与发起人不能为同一管理员账号（Maker-Checker 铁律）。
func ValidateMakerChecker(applicantID, reviewerID uint64) error {
	if applicantID == 0 || reviewerID == 0 {
		return fmt.Errorf("%w: applicant_id and reviewer_id must be positive", ErrSelfApprovalDeny)
	}
	if applicantID == reviewerID {
		return ErrSelfApprovalDeny
	}
	return nil
}

// CalcWithdrawQuote 按商户提现手续费配置与汇率上浮比例精算提现手续费、成交汇率及实际转出金额。
func CalcWithdrawQuote(in WithdrawQuoteInput) (*WithdrawQuoteResult, error) {
	applyAmt := money.RoundAmount(in.ApplyAmount)
	if applyAmt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: apply_amount=%s", ErrInvalidAmount, in.ApplyAmount)
	}

	var feeAmt decimal.Decimal
	if in.HasOverrideFee {
		feeAmt = money.RoundAmount(in.OverrideFee)
	} else {
		switch in.FeeType {
		case 0, WithdrawFeeFixed:
			feeAmt = money.RoundAmount(in.FeeFixed)
		case WithdrawFeeRate:
			if in.FeeRate.IsNegative() || in.FeeRate.GreaterThanOrEqual(decimal.NewFromInt(1)) {
				return nil, fmt.Errorf("%w: withdraw fee_rate=%s", ErrInvalidAmount, in.FeeRate)
			}
			feeAmt = money.RoundAmount(applyAmt.Mul(in.FeeRate))
		case WithdrawFeeRateFixed:
			if in.FeeRate.IsNegative() || in.FeeRate.GreaterThanOrEqual(decimal.NewFromInt(1)) {
				return nil, fmt.Errorf("%w: withdraw fee_rate=%s", ErrInvalidAmount, in.FeeRate)
			}
			feeAmt = money.RoundAmount(applyAmt.Mul(in.FeeRate).Add(in.FeeFixed))
		default:
			return nil, fmt.Errorf("%w: unknown withdraw fee_type=%d", ErrInvalidAmount, in.FeeType)
		}
	}
	if feeAmt.IsNegative() || feeAmt.GreaterThanOrEqual(applyAmt) {
		return nil, fmt.Errorf("%w: withdraw fee %s must be in [0, apply_amount %s)", ErrInvalidAmount, feeAmt, applyAmt)
	}

	netAmt := money.RoundAmount(applyAmt.Sub(feeAmt))
	baseRate := in.BaseFxRate.Round(money.DBRateScale)
	markup := in.FxMarkupRate.Round(money.DBRateScale)
	if markup.IsNegative() || markup.GreaterThanOrEqual(decimal.NewFromInt(1)) {
		return nil, fmt.Errorf("%w: fx_markup_rate=%s", ErrInvalidAmount, in.FxMarkupRate)
	}

	cur := strings.ToUpper(strings.TrimSpace(in.Currency))
	payoutCur := strings.ToUpper(strings.TrimSpace(in.PayoutCurrency))
	sameCurrency := payoutCur == "" || payoutCur == cur

	var execRate decimal.Decimal
	if in.OverrideFxRate.GreaterThan(decimal.Zero) {
		execRate = in.OverrideFxRate.Round(money.DBRateScale)
		if baseRate.LessThanOrEqual(decimal.Zero) {
			baseRate = execRate
		}
	} else if sameCurrency {
		if baseRate.LessThanOrEqual(decimal.Zero) {
			baseRate = decimal.NewFromInt(1).Round(money.DBRateScale)
		}
		execRate = decimal.NewFromInt(1).Round(money.DBRateScale)
	} else {
		if baseRate.LessThanOrEqual(decimal.Zero) {
			return nil, fmt.Errorf("%w: base_fx_rate must be positive for cross-currency withdraw", ErrInvalidAmount)
		}
		execRate = baseRate.Mul(decimal.NewFromInt(1).Add(markup)).Round(money.DBRateScale)
	}

	payoutAmt := money.RoundAmount(netAmt.Mul(execRate))
	if payoutAmt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: payout_amount=%s", ErrInvalidAmount, payoutAmt)
	}

	return &WithdrawQuoteResult{
		FeeAmount:    feeAmt,
		NetAmount:    netAmt,
		BaseFxRate:   baseRate,
		FxMarkupRate: markup,
		ExecRate:     execRate,
		PayoutAmount: payoutAmt,
	}, nil
}

// PlanDepositCredit 计算商户内充审核通过入可用余额的复式分录计划（PLATFORM_CLEARING -> 商户可用池）。
func PlanDepositCredit(in DepositCreditInput) (*OpsPlan, error) {
	amt := money.RoundAmount(in.CreditAmount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: credit_amount=%s", ErrInvalidAmount, in.CreditAmount)
	}
	// 只进不出（Status=2）仍允许充值入账，但全冻结与已销户禁止入账
	if in.MerchantAccount.Status == AccountStatusFreezeAll || in.MerchantAccount.Status == AccountStatusClosed {
		return nil, fmt.Errorf("%w: account status=%d", ErrAccountRestricted, in.MerchantAccount.Status)
	}

	book := newLedgerBook(in.MerchantAccount, in.ClearingAccount)
	if err := book.post(in.ClearingAccount.ID, PoolAvailable, DirDebit, BizDepositCredit, in.DepositNo, amt, "内充收款入清算往来"); err != nil {
		return nil, err
	}
	if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirCredit, BizDepositCredit, in.DepositNo, amt, "商户内充审核入可用余额"); err != nil {
		return nil, err
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	return &OpsPlan{
		BizType:      BizDepositCredit,
		Deltas:       book.deltas,
		Entries:      book.entries,
		AfterPrimary: *book.accounts[in.MerchantAccount.ID],
	}, nil
}

// PlanWithdrawFreeze 计算商户提现下单预冻结计划（available -> frozen），仅正常态账户可发起。
func PlanWithdrawFreeze(in WithdrawFreezeInput) (*OpsPlan, error) {
	amt := money.RoundAmount(in.ApplyAmount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: apply_amount=%s", ErrInvalidAmount, in.ApplyAmount)
	}
	if in.MerchantAccount.Status != AccountStatusNormal {
		return nil, fmt.Errorf("%w: account status=%d", ErrAccountRestricted, in.MerchantAccount.Status)
	}
	if in.MerchantAccount.AvailableBalance.LessThan(amt) {
		return nil, ErrInsufficientBalance
	}

	book := newLedgerBook(in.MerchantAccount)
	if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirDebit, BizWithdrawFreeze, in.WithdrawNo, amt, "提现申请预冻结可用余额"); err != nil {
		return nil, err
	}
	if err := book.post(in.MerchantAccount.ID, PoolFrozen, DirCredit, BizWithdrawFreeze, in.WithdrawNo, amt, "提现申请转入业务冻结池"); err != nil {
		return nil, err
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	return &OpsPlan{
		BizType:      BizWithdrawFreeze,
		Deltas:       book.deltas,
		Entries:      book.entries,
		AfterPrimary: *book.accounts[in.MerchantAccount.ID],
	}, nil
}

// PlanWithdrawComplete 计算商户提现打款确认实扣计划：从冻结池扣减总申请额，净出金入清算户，手续费拆入平台手续费户。
func PlanWithdrawComplete(in WithdrawCompleteInput) (*OpsPlan, error) {
	amt := money.RoundAmount(in.ApplyAmount)
	fee := money.RoundAmount(in.FeeAmount)
	if amt.LessThanOrEqual(decimal.Zero) || fee.IsNegative() || fee.GreaterThanOrEqual(amt) {
		return nil, fmt.Errorf("%w: apply=%s fee=%s", ErrInvalidAmount, in.ApplyAmount, in.FeeAmount)
	}
	if in.MerchantAccount.FrozenBalance.LessThan(amt) {
		return nil, ErrInsufficientFrozen
	}

	netOut := money.RoundAmount(amt.Sub(fee))
	book := newLedgerBook(in.MerchantAccount, in.ClearingAccount, in.FeeAccount)
	if err := book.post(in.MerchantAccount.ID, PoolFrozen, DirDebit, BizWithdrawComplete, in.WithdrawNo, amt, "提现打款完成实扣冻结金额"); err != nil {
		return nil, err
	}
	if netOut.GreaterThan(decimal.Zero) {
		if err := book.post(in.ClearingAccount.ID, PoolAvailable, DirCredit, BizWithdrawComplete, in.WithdrawNo, netOut, "提现净出金入清算户"); err != nil {
			return nil, err
		}
	}
	if fee.GreaterThan(decimal.Zero) {
		if err := book.post(in.FeeAccount.ID, PoolAvailable, DirCredit, BizWithdrawComplete, in.WithdrawNo, fee, "提现手续费收入"); err != nil {
			return nil, err
		}
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	return &OpsPlan{
		BizType:      BizWithdrawComplete,
		Deltas:       book.deltas,
		Entries:      book.entries,
		AfterPrimary: *book.accounts[in.MerchantAccount.ID],
	}, nil
}

// PlanWithdrawUnfreeze 计算商户提现驳回/取消的全额解冻退回计划（frozen -> available）。
func PlanWithdrawUnfreeze(in WithdrawUnfreezeInput) (*OpsPlan, error) {
	amt := money.RoundAmount(in.UnfreezeAmount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: unfreeze_amount=%s", ErrInvalidAmount, in.UnfreezeAmount)
	}
	if in.MerchantAccount.FrozenBalance.LessThan(amt) {
		return nil, ErrInsufficientFrozen
	}

	book := newLedgerBook(in.MerchantAccount)
	if err := book.post(in.MerchantAccount.ID, PoolFrozen, DirDebit, BizWithdrawUnfreeze, in.WithdrawNo, amt, "提现驳回/取消释放冻结"); err != nil {
		return nil, err
	}
	if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirCredit, BizWithdrawUnfreeze, in.WithdrawNo, amt, "提现驳回/取消资金退回可用余额"); err != nil {
		return nil, err
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	return &OpsPlan{
		BizType:      BizWithdrawUnfreeze,
		Deltas:       book.deltas,
		Entries:      book.entries,
		AfterPrimary: *book.accounts[in.MerchantAccount.ID],
	}, nil
}

// PlanManualAdjust 计算人工调账审批通过后的复式分录计划，强制校验 Maker-Checker 双人不同账号与非负池约束。
func PlanManualAdjust(in ManualAdjustInput) (*OpsPlan, error) {
	if err := ValidateMakerChecker(in.ApplicantID, in.ReviewerID); err != nil {
		return nil, err
	}
	amt := money.RoundAmount(in.Amount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: amount=%s", ErrInvalidAmount, in.Amount)
	}
	if in.PoolType < PoolAvailable || in.PoolType > PoolAdvance {
		return nil, fmt.Errorf("%w: %d", ErrInvalidPoolType, in.PoolType)
	}
	if in.Direction != DirCredit && in.Direction != DirDebit {
		return nil, fmt.Errorf("%w: %d", ErrInvalidDirection, in.Direction)
	}
	if in.TargetAccount.Status == AccountStatusClosed {
		return nil, fmt.Errorf("%w: account status=%d", ErrAccountRestricted, in.TargetAccount.Status)
	}

	if in.PoolType == PoolAdvance {
		book := newLedgerBook(in.TargetAccount, in.AdvanceAccount)
		if in.Direction == DirCredit {
			if err := book.post(in.AdvanceAccount.ID, PoolAvailable, DirDebit, BizManualAdjust, in.AdjustNo, amt, "人工调账发放预支垫资"); err != nil {
				return nil, err
			}
			if err := book.post(in.TargetAccount.ID, PoolAvailable, DirCredit, BizManualAdjust, in.AdjustNo, amt, "人工预支调增入可用余额"); err != nil {
				return nil, err
			}
			if err := book.post(in.TargetAccount.ID, PoolAdvance, DirCredit, BizManualAdjust, in.AdjustNo, amt, "人工预支调增记待归还台账"); err != nil {
				return nil, err
			}
		} else {
			if err := book.post(in.TargetAccount.ID, PoolAvailable, DirDebit, BizManualAdjust, in.AdjustNo, amt, "人工调账从可用余额归还预支"); err != nil {
				return nil, err
			}
			if err := book.post(in.TargetAccount.ID, PoolAdvance, DirDebit, BizManualAdjust, in.AdjustNo, amt, "人工调账核减待归还预支余额"); err != nil {
				return nil, err
			}
			if err := book.post(in.AdvanceAccount.ID, PoolAvailable, DirCredit, BizManualAdjust, in.AdjustNo, amt, "平台收回人工预支垫资"); err != nil {
				return nil, err
			}
		}
		if err := VerifyBalanced(book.entries); err != nil {
			return nil, err
		}
		return &OpsPlan{
			BizType:      BizManualAdjust,
			Deltas:       book.deltas,
			Entries:      book.entries,
			AfterPrimary: *book.accounts[in.TargetAccount.ID],
		}, nil
	}

	book := newLedgerBook(in.TargetAccount, in.ClearingAccount)
	if in.Direction == DirCredit {
		if err := book.post(in.ClearingAccount.ID, PoolAvailable, DirDebit, BizManualAdjust, in.AdjustNo, amt, "人工调增对应清算往来"); err != nil {
			return nil, err
		}
		if err := book.post(in.TargetAccount.ID, in.PoolType, DirCredit, BizManualAdjust, in.AdjustNo, amt, "人工调增目标资金池"); err != nil {
			return nil, err
		}
	} else {
		if err := book.post(in.TargetAccount.ID, in.PoolType, DirDebit, BizManualAdjust, in.AdjustNo, amt, "人工调减目标资金池"); err != nil {
			return nil, err
		}
		if err := book.post(in.ClearingAccount.ID, PoolAvailable, DirCredit, BizManualAdjust, in.AdjustNo, amt, "人工调减收回清算往来"); err != nil {
			return nil, err
		}
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	return &OpsPlan{
		BizType:      BizManualAdjust,
		Deltas:       book.deltas,
		Entries:      book.entries,
		AfterPrimary: *book.accounts[in.TargetAccount.ID],
	}, nil
}

// PlanFixedReserveOp 计算人工定额保证金划转（Action=1: available->fixed_reserve）与释放（Action=2: fixed_reserve->available）计划。
func PlanFixedReserveOp(in FixedReserveOpInput) (*OpsPlan, error) {
	amt := money.RoundAmount(in.Amount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: amount=%s", ErrInvalidAmount, in.Amount)
	}

	book := newLedgerBook(in.MerchantAccount)
	var bizType string
	switch in.Action {
	case 1:
		if in.MerchantAccount.Status == AccountStatusFreezeAll || in.MerchantAccount.Status == AccountStatusClosed {
			return nil, fmt.Errorf("%w: account status=%d", ErrAccountRestricted, in.MerchantAccount.Status)
		}
		if in.MerchantAccount.AvailableBalance.LessThan(amt) {
			return nil, ErrInsufficientBalance
		}
		bizType = BizFixedReserveHold
		if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirDebit, bizType, in.ReserveNo, amt, "可用余额人工划转定额保证金"); err != nil {
			return nil, err
		}
		if err := book.post(in.MerchantAccount.ID, PoolFixedReserve, DirCredit, bizType, in.ReserveNo, amt, "人工转入定额保证金池"); err != nil {
			return nil, err
		}
	case 2:
		if in.MerchantAccount.Status == AccountStatusClosed {
			return nil, fmt.Errorf("%w: account status=%d", ErrAccountRestricted, in.MerchantAccount.Status)
		}
		if in.MerchantAccount.FixedReserveBalance.LessThan(amt) {
			return nil, ErrInsufficientBalance
		}
		bizType = BizFixedReserveRelease
		if err := book.post(in.MerchantAccount.ID, PoolFixedReserve, DirDebit, bizType, in.ReserveNo, amt, "人工释放定额保证金"); err != nil {
			return nil, err
		}
		if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirCredit, bizType, in.ReserveNo, amt, "定额保证金释放入可用余额"); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%w: invalid fixed reserve action %d", ErrInvalidDirection, in.Action)
	}

	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	return &OpsPlan{
		BizType:      bizType,
		Deltas:       book.deltas,
		Entries:      book.entries,
		AfterPrimary: *book.accounts[in.MerchantAccount.ID],
	}, nil
}

// PlanAdvanceGrant 计算人工预支发放计划：校验预支开关与额度上限，平台垫资户出款、商户可用与预支池同步记增。
func PlanAdvanceGrant(in AdvanceGrantInput) (*OpsPlan, error) {
	amt := money.RoundAmount(in.Amount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: amount=%s", ErrInvalidAmount, in.Amount)
	}
	if !in.Policy.AdvanceEnabled {
		return nil, ErrAdvanceDisabled
	}
	if in.MerchantAccount.Status != AccountStatusNormal {
		return nil, fmt.Errorf("%w: account status=%d", ErrAccountRestricted, in.MerchantAccount.Status)
	}
	if in.Policy.AdvanceLimit.GreaterThan(decimal.Zero) {
		projected := money.RoundAmount(in.MerchantAccount.AdvanceBalance.Add(amt))
		if projected.GreaterThan(in.Policy.AdvanceLimit) {
			return nil, fmt.Errorf("%w: projected=%s limit=%s", ErrAdvanceLimitExceed, projected, in.Policy.AdvanceLimit)
		}
	}

	book := newLedgerBook(in.MerchantAccount, in.AdvanceAccount)
	if err := book.post(in.AdvanceAccount.ID, PoolAvailable, DirDebit, BizAdvanceGrant, in.AdvanceNo, amt, "平台垫资户发放预支款"); err != nil {
		return nil, err
	}
	if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirCredit, BizAdvanceGrant, in.AdvanceNo, amt, "人工预支发放至可用余额"); err != nil {
		return nil, err
	}
	if err := book.post(in.MerchantAccount.ID, PoolAdvance, DirCredit, BizAdvanceGrant, in.AdvanceNo, amt, "登记商户待归还预支负债"); err != nil {
		return nil, err
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	return &OpsPlan{
		BizType:      BizAdvanceGrant,
		Deltas:       book.deltas,
		Entries:      book.entries,
		AfterPrimary: *book.accounts[in.MerchantAccount.ID],
	}, nil
}

// PlanManualFreezeOp 计算人工/风控余额冻结（Action=1: available->frozen）与解冻（Action=2: frozen->available）计划。
func PlanManualFreezeOp(in ManualFreezeOpInput) (*OpsPlan, error) {
	amt := money.RoundAmount(in.Amount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: amount=%s", ErrInvalidAmount, in.Amount)
	}
	if in.MerchantAccount.Status == AccountStatusClosed {
		return nil, fmt.Errorf("%w: account status=%d", ErrAccountRestricted, in.MerchantAccount.Status)
	}

	book := newLedgerBook(in.MerchantAccount)
	var bizType string
	switch in.Action {
	case 1:
		if in.MerchantAccount.AvailableBalance.LessThan(amt) {
			return nil, ErrInsufficientBalance
		}
		bizType = BizManualFreeze
		if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirDebit, bizType, in.FreezeNo, amt, "人工/风控冻结可用余额"); err != nil {
			return nil, err
		}
		if err := book.post(in.MerchantAccount.ID, PoolFrozen, DirCredit, bizType, in.FreezeNo, amt, "人工/风控转入业务冻结池"); err != nil {
			return nil, err
		}
	case 2:
		if in.MerchantAccount.FrozenBalance.LessThan(amt) {
			return nil, ErrInsufficientFrozen
		}
		bizType = BizManualUnfreeze
		if err := book.post(in.MerchantAccount.ID, PoolFrozen, DirDebit, bizType, in.FreezeNo, amt, "人工/风控解除冻结"); err != nil {
			return nil, err
		}
		if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirCredit, bizType, in.FreezeNo, amt, "解除冻结资金退回可用余额"); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%w: invalid manual freeze action %d", ErrInvalidDirection, in.Action)
	}

	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	return &OpsPlan{
		BizType:      bizType,
		Deltas:       book.deltas,
		Entries:      book.entries,
		AfterPrimary: *book.accounts[in.MerchantAccount.ID],
	}, nil
}

// PlanMerchantTransfer 计算商户间同币种可用余额互转的复式分录计划，校验同币种、同户禁止与状态准入。
func PlanMerchantTransfer(in MerchantTransferInput) (*OpsPlan, error) {
	amt := money.RoundAmount(in.Amount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: amount=%s", ErrInvalidAmount, in.Amount)
	}
	if in.FromAccount.ID == 0 || in.FromAccount.ID == in.ToAccount.ID {
		return nil, ErrSameAccountTransfer
	}
	fromCcy := strings.ToUpper(strings.TrimSpace(in.FromAccount.Currency))
	toCcy := strings.ToUpper(strings.TrimSpace(in.ToAccount.Currency))
	if fromCcy == "" || fromCcy != toCcy {
		return nil, fmt.Errorf("%w: from=%s to=%s", ErrCurrencyMismatch, in.FromAccount.Currency, in.ToAccount.Currency)
	}
	if in.FromAccount.Status != AccountStatusNormal {
		return nil, fmt.Errorf("%w: from account status=%d", ErrAccountRestricted, in.FromAccount.Status)
	}
	// 转入户允许正常(1)或只进不出(2)，禁止全冻结(3)/已销户(4)
	if in.ToAccount.Status == AccountStatusFreezeAll || in.ToAccount.Status == AccountStatusClosed {
		return nil, fmt.Errorf("%w: to account status=%d", ErrAccountRestricted, in.ToAccount.Status)
	}
	if in.FromAccount.AvailableBalance.LessThan(amt) {
		return nil, ErrInsufficientBalance
	}

	book := newLedgerBook(in.FromAccount, in.ToAccount)
	if err := book.post(in.FromAccount.ID, PoolAvailable, DirDebit, BizMerchantTransfer, in.TransferNo, amt, fmt.Sprintf("商户互转转出至 %s", in.ToAccount.AccountNo)); err != nil {
		return nil, err
	}
	if err := book.post(in.ToAccount.ID, PoolAvailable, DirCredit, BizMerchantTransfer, in.TransferNo, amt, fmt.Sprintf("商户互转收自 %s", in.FromAccount.AccountNo)); err != nil {
		return nil, err
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	return &OpsPlan{
		BizType:      BizMerchantTransfer,
		Deltas:       book.deltas,
		Entries:      book.entries,
		AfterPrimary: *book.accounts[in.FromAccount.ID],
		AfterCounter: *book.accounts[in.ToAccount.ID],
	}, nil
}
