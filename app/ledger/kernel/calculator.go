package kernel

import (
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/pkg/money"
)

// ledgerBook 内部记账推演器：维护事务内各账户即时余额快照，确保每一条分录的
// balance_before / balance_after 连续无断点，并同步累计各账户净变动 AccountDelta。
type ledgerBook struct {
	accounts map[int64]*AccountState
	deltas   map[int64]*AccountDelta
	entries  []EntryLeg
}

func newLedgerBook(states ...AccountState) *ledgerBook {
	b := &ledgerBook{
		accounts: make(map[int64]*AccountState, len(states)),
		deltas:   make(map[int64]*AccountDelta, len(states)),
	}
	for _, s := range states {
		if s.ID == 0 {
			continue
		}
		cp := s.Clone()
		b.accounts[cp.ID] = &cp
	}
	return b
}

// post 向指定账户的指定资金池记入一条分录（amount 必须严格大于 0）。
func (b *ledgerBook) post(accountID, poolType, dir int64, bizType, bizNo string, amount decimal.Decimal, remark string) error {
	amt := money.RoundAmount(amount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil
	}
	acc, ok := b.accounts[accountID]
	if !ok {
		return fmt.Errorf("ledger: account %d not loaded in ledgerBook", accountID)
	}
	before := acc.PoolBalance(poolType)
	signed := amt
	if dir == DirDebit {
		signed = amt.Neg()
	}
	after := money.RoundAmount(before.Add(signed))

	// 非平台账户的任意资金池严禁出现负余额
	if acc.OwnerType != OwnerPlatform && after.IsNegative() {
		if poolType == PoolFrozen {
			return ErrInsufficientFrozen
		}
		return ErrInsufficientBalance
	}

	switch poolType {
	case PoolAvailable:
		acc.AvailableBalance = after
	case PoolPending:
		acc.PendingBalance = after
	case PoolFrozen:
		acc.FrozenBalance = after
	case PoolRollingReserve:
		acc.RollingReserveBalance = after
	case PoolFixedReserve:
		acc.FixedReserveBalance = after
	case PoolAdvance:
		acc.AdvanceBalance = after
	default:
		return fmt.Errorf("ledger: unknown pool type %d", poolType)
	}

	d, exists := b.deltas[accountID]
	if !exists {
		d = &AccountDelta{AccountID: accountID, OwnerType: acc.OwnerType}
		b.deltas[accountID] = d
	}
	switch poolType {
	case PoolAvailable:
		d.AvailableDelta = money.RoundAmount(d.AvailableDelta.Add(signed))
	case PoolPending:
		d.PendingDelta = money.RoundAmount(d.PendingDelta.Add(signed))
	case PoolFrozen:
		d.FrozenDelta = money.RoundAmount(d.FrozenDelta.Add(signed))
	case PoolRollingReserve:
		d.RollingReserveDelta = money.RoundAmount(d.RollingReserveDelta.Add(signed))
	case PoolFixedReserve:
		d.FixedReserveDelta = money.RoundAmount(d.FixedReserveDelta.Add(signed))
	case PoolAdvance:
		d.AdvanceDelta = money.RoundAmount(d.AdvanceDelta.Add(signed))
	}

	b.entries = append(b.entries, EntryLeg{
		AccountID:     acc.ID,
		OwnerType:     acc.OwnerType,
		OwnerID:       acc.OwnerID,
		AccountSub:    acc.AccountSubType,
		Currency:      acc.Currency,
		PoolType:      poolType,
		Direction:     dir,
		BizType:       bizType,
		BizNo:         bizNo,
		Amount:        amt,
		BalanceBefore: before,
		BalanceAfter:  after,
		Remark:        remark,
	})
	return nil
}

// VerifyBalanced 对生成的复式分录执行硬性数学守恒检查：
//   - 所有分录金额必须严格大于 0；
//   - 所有资产/托管/清算类资金池（PoolType != PoolAdvance）的全局带符号净变动总和必须严格等于 0；
//   - 每个账户同一资金池连续分录的 balance_before 必须严格等于前一条的 balance_after。
func VerifyBalanced(entries []EntryLeg) error {
	if len(entries) == 0 {
		return nil
	}
	netCustody := decimal.Zero
	type acctPool struct {
		accountID int64
		poolType  int64
	}
	lastAfter := make(map[acctPool]decimal.Decimal)

	for i, e := range entries {
		if e.Amount.LessThanOrEqual(decimal.Zero) {
			return fmt.Errorf("%w: entry[%d] non-positive amount %s", ErrUnbalancedEntries, i, e.Amount)
		}
		signed := e.Amount
		if e.Direction == DirDebit {
			signed = e.Amount.Neg()
		} else if e.Direction != DirCredit {
			return fmt.Errorf("%w: entry[%d] invalid direction %d", ErrUnbalancedEntries, i, e.Direction)
		}

		expectedAfter := money.RoundAmount(e.BalanceBefore.Add(signed))
		if !expectedAfter.Equal(e.BalanceAfter) {
			return fmt.Errorf("%w: entry[%d] snapshot mismatch before=%s delta=%s after=%s",
				ErrUnbalancedEntries, i, e.BalanceBefore, signed, e.BalanceAfter)
		}
		key := acctPool{accountID: e.AccountID, poolType: e.PoolType}
		if prev, ok := lastAfter[key]; ok && !prev.Equal(e.BalanceBefore) {
			return fmt.Errorf("%w: entry[%d] discontinuity prev_after=%s current_before=%s",
				ErrUnbalancedEntries, i, prev, e.BalanceBefore)
		}
		lastAfter[key] = e.BalanceAfter

		// PoolAdvance 为负债备查池，其冲减与 PLATFORM_ADVANCE 现金回笼配对平衡
		if e.PoolType != PoolAdvance {
			netCustody = money.RoundAmount(netCustody.Add(signed))
		}
	}
	if !netCustody.IsZero() {
		return fmt.Errorf("%w: custody/clearing net sum = %s (must be 0)", ErrUnbalancedEntries, netCustody)
	}
	return nil
}

// PlanPayinCredit 依据账户六池余额、结算策略及未结清欠款/预支台账，计算代收成功入账的完整复式分录计划。
// 支持 T+N 入待结算与 T+0 实时入可用，T+0 路径严格执行「待补扣队列 -> 预支归还 -> 定额保补足 -> 留存可用」三级瀑布。
func PlanPayinCredit(in PayinCreditInput) (*PayinCreditPlan, error) {
	orderAmt := money.RoundAmount(in.OrderAmount)
	feeAmt := money.RoundAmount(in.MerchantFee)
	if orderAmt.LessThanOrEqual(decimal.Zero) || feeAmt.IsNegative() || feeAmt.GreaterThan(orderAmt) {
		return nil, fmt.Errorf("%w: order=%s fee=%s", ErrInvalidAmount, in.OrderAmount, in.MerchantFee)
	}
	if in.MerchantAccount.Status == AccountStatusFreezeAll || in.MerchantAccount.Status == AccountStatusClosed {
		return nil, fmt.Errorf("%w: account status=%d", ErrAccountRestricted, in.MerchantAccount.Status)
	}

	now := in.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	book := newLedgerBook(in.MerchantAccount, in.ClearingAccount, in.FeeAccount, in.AdvanceAccount)

	// 1. 计算滚动保证金（受滚保上限 cap 约束，且不超过扣费后可入账净额）
	afterFee := money.RoundAmount(orderAmt.Sub(feeAmt))
	var rollingAmt decimal.Decimal
	if in.Policy.RollingReserveEnabled && in.Policy.RollingReserveRate.GreaterThan(decimal.Zero) {
		rollingAmt = money.CalcRollingReserve(orderAmt, in.Policy.RollingReserveRate, in.MerchantAccount.RollingReserveBalance, in.Policy.RollingReserveCap)
		if rollingAmt.GreaterThan(afterFee) {
			rollingAmt = afterFee
		}
	}
	netCredit := money.RoundAmount(afterFee.Sub(rollingAmt))

	// 2. 平台清算户与手续费户记账：PLATFORM_CLEARING - orderAmt，PLATFORM_FEE + feeAmt
	if err := book.post(in.ClearingAccount.ID, PoolAvailable, DirDebit, BizPayinCredit, in.OrderNo, orderAmt, "代收清算应收"); err != nil {
		return nil, err
	}
	if feeAmt.GreaterThan(decimal.Zero) {
		if err := book.post(in.FeeAccount.ID, PoolAvailable, DirCredit, BizPayinCredit, in.OrderNo, feeAmt, "代收手续费收入"); err != nil {
			return nil, err
		}
	}

	// 3. 商户滚动保证金入池
	var rollingReleaseAt time.Time
	if rollingAmt.GreaterThan(decimal.Zero) {
		if err := book.post(in.MerchantAccount.ID, PoolRollingReserve, DirCredit, BizPayinCredit, in.OrderNo, rollingAmt, "代收计提滚动保证金"); err != nil {
			return nil, err
		}
		days := in.Policy.RollingReserveDays
		if days == 0 {
			days = 90
		}
		rollingReleaseAt = now.AddDate(0, 0, int(days))
	}

	plan := &PayinCreditPlan{
		NetCreditAmount:      netCredit,
		RollingReserveAmount: rollingAmt,
		RollingReleaseAt:     rollingReleaseAt,
	}

	// 4. 判断入待结算（T+N / D+N）还是实时入可用（T+0）
	settleToPending := in.Policy.SettleCycleType != SettleCycleReal && in.Policy.SettleDays > 0
	plan.SettleToPending = settleToPending
	if settleToPending {
		if in.Policy.SettleCycleType == SettleCycleTN {
			plan.SettleAt = AddBusinessDays(now, int(in.Policy.SettleDays), in.HolidayOverrides)
		} else {
			plan.SettleAt = now.AddDate(0, 0, int(in.Policy.SettleDays))
		}
		if netCredit.GreaterThan(decimal.Zero) {
			if err := book.post(in.MerchantAccount.ID, PoolPending, DirCredit, BizPayinCredit, in.OrderNo, netCredit, "代收净额入待结算池"); err != nil {
				return nil, err
			}
		}
	} else {
		// T+0 实时入可用余额
		if netCredit.GreaterThan(decimal.Zero) {
			if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirCredit, BizPayinCredit, in.OrderNo, netCredit, "代收净额实时入可用余额"); err != nil {
				return nil, err
			}
		}
		wf, err := applyCreditWaterfall(book, BizPayinCredit, in.OrderNo, in.MerchantAccount.ID, in.ClearingAccount.ID, in.FeeAccount.ID, in.AdvanceAccount.ID, netCredit, in.Policy, in.PendingDeducts, in.OpenAdvances)
		if err != nil {
			return nil, err
		}
		plan.PendingDeductApplies = wf.PendingDeductApplies
		plan.PendingDeductTotal = wf.PendingDeductTotal
		plan.AdvanceRepayApplies = wf.AdvanceRepayApplies
		plan.AdvanceRepaidTotal = wf.AdvanceRepaidTotal
		plan.FixedReserveFilled = wf.FixedReserveFilled
	}

	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	plan.Deltas = book.deltas
	plan.Entries = book.entries
	plan.AfterMerchant = *book.accounts[in.MerchantAccount.ID]
	return plan, nil
}

// applyCreditWaterfall 对新进入商户可用池的资金执行「待补扣队列 FIFO -> 预支归还 FIFO -> 定额保缺口补足」三级自动抵扣瀑布。
// 严格仅消耗本次新入可用额 remaining，绝不额外侵占商户原有可用余额。
func applyCreditWaterfall(
	book *ledgerBook,
	bizType, bizNo string,
	merchantID, clearingID, feeID, advanceID int64,
	incomingAvailable decimal.Decimal,
	policy PolicySnapshot,
	pendingDeducts []PendingDeductSnapshot,
	openAdvances []AdvanceSnapshot,
) (*WaterfallCreditPlan, error) {
	out := &WaterfallCreditPlan{}
	remaining := money.RoundAmount(incomingAvailable)
	if remaining.LessThanOrEqual(decimal.Zero) {
		return out, nil
	}

	// 瀑布第 1 级：待补扣队列 FIFO（退款/拒付历史欠费优先补扣；费用类贷记 PLATFORM_FEE，本金类贷记 PLATFORM_CLEARING）
	for _, item := range pendingDeducts {
		if remaining.LessThanOrEqual(decimal.Zero) {
			break
		}
		if item.RemainAmount.LessThanOrEqual(decimal.Zero) {
			continue
		}
		take := money.RoundAmount(decimal.Min(remaining, item.RemainAmount))
		if err := book.post(merchantID, PoolAvailable, DirDebit, bizType, bizNo, take, "自动补扣待扣单:"+item.DeductNo); err != nil {
			return nil, err
		}
		targetPlatformID := clearingID
		creditRemark := "收回商户待补扣本金欠款:" + item.DeductNo
		if IsFeePendingDeductSource(item.SourceType) && feeID > 0 {
			targetPlatformID = feeID
			creditRemark = "收回商户待补扣费用欠款:" + item.DeductNo
		}
		if err := book.post(targetPlatformID, PoolAvailable, DirCredit, bizType, bizNo, take, creditRemark); err != nil {
			return nil, err
		}
		newRem := money.RoundAmount(item.RemainAmount.Sub(take))
		out.PendingDeductApplies = append(out.PendingDeductApplies, PendingDeductApply{
			ID:             item.ID,
			DeductNo:       item.DeductNo,
			AppliedAmount:  take,
			NewRemain:      newRem,
			FullyCompleted: newRem.IsZero(),
		})
		out.PendingDeductTotal = money.RoundAmount(out.PendingDeductTotal.Add(take))
		remaining = money.RoundAmount(remaining.Sub(take))
	}

	// 瀑布第 2 级：已预支余额 FIFO 自动冲抵归还
	if policy.AdvanceAutoRepay && remaining.GreaterThan(decimal.Zero) && advanceID > 0 && book.accounts[merchantID].AdvanceBalance.GreaterThan(decimal.Zero) {
		for _, adv := range openAdvances {
			if remaining.LessThanOrEqual(decimal.Zero) {
				break
			}
			curAdv := book.accounts[merchantID].AdvanceBalance
			if curAdv.LessThanOrEqual(decimal.Zero) || adv.RemainAmount.LessThanOrEqual(decimal.Zero) {
				break
			}
			take := money.RoundAmount(decimal.Min(remaining, decimal.Min(adv.RemainAmount, curAdv)))
			if take.LessThanOrEqual(decimal.Zero) {
				continue
			}
			if err := book.post(merchantID, PoolAvailable, DirDebit, bizType, bizNo, take, "入账自动归还预支:"+adv.AdvanceNo); err != nil {
				return nil, err
			}
			if err := book.post(merchantID, PoolAdvance, DirDebit, bizType, bizNo, take, "核减已预支余额:"+adv.AdvanceNo); err != nil {
				return nil, err
			}
			if err := book.post(advanceID, PoolAvailable, DirCredit, bizType, bizNo, take, "平台收回商户预支款:"+adv.AdvanceNo); err != nil {
				return nil, err
			}
			newRem := money.RoundAmount(adv.RemainAmount.Sub(take))
			out.AdvanceRepayApplies = append(out.AdvanceRepayApplies, AdvanceRepayApply{
				ID:             adv.ID,
				AdvanceNo:      adv.AdvanceNo,
				RepaidAmount:   take,
				NewRemain:      newRem,
				FullyCompleted: newRem.IsZero(),
			})
			out.AdvanceRepaidTotal = money.RoundAmount(out.AdvanceRepaidTotal.Add(take))
			remaining = money.RoundAmount(remaining.Sub(take))
		}
	}

	// 瀑布第 3 级：定额保证金缺口自动补足
	if policy.FixedReserveAutoFill && remaining.GreaterThan(decimal.Zero) && policy.FixedReserveTarget.GreaterThan(decimal.Zero) {
		curFixed := book.accounts[merchantID].FixedReserveBalance
		gap := money.RoundAmount(policy.FixedReserveTarget.Sub(curFixed))
		if gap.GreaterThan(decimal.Zero) {
			fill := money.RoundAmount(decimal.Min(remaining, gap))
			if err := book.post(merchantID, PoolAvailable, DirDebit, bizType, bizNo, fill, "入账自动补足定额保证金"); err != nil {
				return nil, err
			}
			if err := book.post(merchantID, PoolFixedReserve, DirCredit, bizType, bizNo, fill, "定额保证金缺口补足入池"); err != nil {
				return nil, err
			}
			out.FixedReserveFilled = fill
		}
	}
	return out, nil
}

// PlanDepositCreditWithWaterfall 计算商户内充审核入账并联动三级自动抵扣瀑布（欠款补扣 -> 预支归还 -> 定额保补足）的复式分录计划。
func PlanDepositCreditWithWaterfall(in DepositWaterfallInput) (*WaterfallCreditPlan, error) {
	amt := money.RoundAmount(in.CreditAmount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: credit_amount=%s", ErrInvalidAmount, in.CreditAmount)
	}
	if in.MerchantAccount.Status == AccountStatusFreezeAll || in.MerchantAccount.Status == AccountStatusClosed {
		return nil, fmt.Errorf("%w: account status=%d", ErrAccountRestricted, in.MerchantAccount.Status)
	}

	book := newLedgerBook(in.MerchantAccount, in.ClearingAccount, in.FeeAccount, in.AdvanceAccount)
	if err := book.post(in.ClearingAccount.ID, PoolAvailable, DirDebit, BizDepositCredit, in.DepositNo, amt, "内充收款入清算往来"); err != nil {
		return nil, err
	}
	if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirCredit, BizDepositCredit, in.DepositNo, amt, "商户内充审核入可用余额"); err != nil {
		return nil, err
	}
	wf, err := applyCreditWaterfall(book, BizDepositCredit, in.DepositNo, in.MerchantAccount.ID, in.ClearingAccount.ID, in.FeeAccount.ID, in.AdvanceAccount.ID, amt, in.Policy, in.PendingDeducts, in.OpenAdvances)
	if err != nil {
		return nil, err
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	wf.Deltas = book.deltas
	wf.Entries = book.entries
	wf.AfterMerchant = *book.accounts[in.MerchantAccount.ID]
	return wf, nil
}

// PlanPoolReleaseWithWaterfall 计算待结算池（PoolPending）或滚动保证金池（PoolRollingReserve）到期释放至可用余额，
// 并自动触发三级抵扣瀑布（欠款补扣 -> 预支归还 -> 定额保补足）的复式分录计划。
func PlanPoolReleaseWithWaterfall(in PoolReleaseInput) (*WaterfallCreditPlan, error) {
	amt := money.RoundAmount(in.ReleaseAmount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: release_amount=%s", ErrInvalidAmount, in.ReleaseAmount)
	}
	if in.SourcePool != PoolPending && in.SourcePool != PoolRollingReserve {
		return nil, fmt.Errorf("%w: source_pool=%d must be pending(2) or rolling_reserve(4)", ErrInvalidPoolType, in.SourcePool)
	}
	if in.MerchantAccount.Status == AccountStatusFreezeAll || in.MerchantAccount.Status == AccountStatusClosed {
		return nil, fmt.Errorf("%w: account status=%d", ErrAccountRestricted, in.MerchantAccount.Status)
	}
	if in.MerchantAccount.PoolBalance(in.SourcePool).LessThan(amt) {
		return nil, fmt.Errorf("%w: pool %d balance %s < release %s", ErrInsufficientBalance, in.SourcePool, in.MerchantAccount.PoolBalance(in.SourcePool), amt)
	}

	debitRemark := "待结算资金到期释放转出"
	creditRemark := "待结算资金到期入可用余额"
	if in.SourcePool == PoolRollingReserve {
		debitRemark = "滚动保证金到期释放转出"
		creditRemark = "滚动保证金到期入可用余额"
	}

	book := newLedgerBook(in.MerchantAccount, in.ClearingAccount, in.FeeAccount, in.AdvanceAccount)
	if err := book.post(in.MerchantAccount.ID, in.SourcePool, DirDebit, in.BizType, in.BizNo, amt, debitRemark); err != nil {
		return nil, err
	}
	if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirCredit, in.BizType, in.BizNo, amt, creditRemark); err != nil {
		return nil, err
	}
	wf, err := applyCreditWaterfall(book, in.BizType, in.BizNo, in.MerchantAccount.ID, in.ClearingAccount.ID, in.FeeAccount.ID, in.AdvanceAccount.ID, amt, in.Policy, in.PendingDeducts, in.OpenAdvances)
	if err != nil {
		return nil, err
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	wf.Deltas = book.deltas
	wf.Entries = book.entries
	wf.AfterMerchant = *book.accounts[in.MerchantAccount.ID]
	return wf, nil
}

// PlanPendingDeductCollect 计算从商户可用余额主动追缴单笔待补扣欠款的复式分录计划：
// 按来源类型将费用类欠款贷记入 PLATFORM_FEE、本金类欠款贷记入 PLATFORM_CLEARING。
func PlanPendingDeductCollect(in PendingDeductCollectInput) (*PendingDeductCollectPlan, error) {
	amt := money.RoundAmount(in.CollectAmount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: collect_amount=%s", ErrInvalidAmount, in.CollectAmount)
	}
	if in.MerchantAccount.Status == AccountStatusFreezeAll || in.MerchantAccount.Status == AccountStatusClosed {
		return nil, fmt.Errorf("%w: account status=%d", ErrAccountRestricted, in.MerchantAccount.Status)
	}
	if in.MerchantAccount.AvailableBalance.LessThan(amt) {
		return nil, ErrInsufficientBalance
	}

	book := newLedgerBook(in.MerchantAccount, in.ClearingAccount, in.FeeAccount)
	if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirDebit, BizPendingDeductCollect, in.DeductNo, amt, "追缴商户待补扣欠款:"+in.DeductNo); err != nil {
		return nil, err
	}
	targetID := in.ClearingAccount.ID
	creditRemark := "追缴待补扣本金入清算户:" + in.DeductNo
	if IsFeePendingDeductSource(in.SourceType) && in.FeeAccount.ID > 0 {
		targetID = in.FeeAccount.ID
		creditRemark = "追缴待补扣费用入平台费户:" + in.DeductNo
	}
	if err := book.post(targetID, PoolAvailable, DirCredit, BizPendingDeductCollect, in.DeductNo, amt, creditRemark); err != nil {
		return nil, err
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	return &PendingDeductCollectPlan{
		CollectedAmount: amt,
		Deltas:          book.deltas,
		Entries:         book.entries,
		AfterMerchant:   *book.accounts[in.MerchantAccount.ID],
	}, nil
}

// PlanDisputeReverse 计算正式拒付胜诉或撤销后向商户退还已扣本金的复式分录计划（PLATFORM_CLEARING -> 商户可用池）。
func PlanDisputeReverse(in DisputeReverseInput) (*DisputeReversePlan, error) {
	amt := money.RoundAmount(in.PrincipalAmount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: principal_amount=%s", ErrInvalidAmount, in.PrincipalAmount)
	}
	if in.MerchantAccount.Status == AccountStatusClosed {
		return nil, fmt.Errorf("%w: closed account cannot receive dispute refund", ErrAccountRestricted)
	}

	book := newLedgerBook(in.MerchantAccount, in.ClearingAccount)
	if err := book.post(in.ClearingAccount.ID, PoolAvailable, DirDebit, BizDisputeReverse, in.BizNo, amt, "拒付胜诉/撤销冲回清算本金"); err != nil {
		return nil, err
	}
	if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirCredit, BizDisputeReverse, in.BizNo, amt, "拒付胜诉/撤销退还商户本金"); err != nil {
		return nil, err
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	return &DisputeReversePlan{
		Deltas:        book.deltas,
		Entries:       book.entries,
		AfterMerchant: *book.accounts[in.MerchantAccount.ID],
	}, nil
}

// PlanPayoutFreeze 计算代付下单预冻结计划（available -> frozen），严格校验账户正常状态与余额充足性。
func PlanPayoutFreeze(in PayoutFreezeInput) (*PayoutFreezePlan, error) {
	amt := money.RoundAmount(in.FreezeAmount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: freeze_amount=%s", ErrInvalidAmount, in.FreezeAmount)
	}
	// 仅 status=1（正常）允许出金冻结；status=2（只进不出）或 3/4 禁止发起代付
	if in.MerchantAccount.Status != AccountStatusNormal {
		return nil, fmt.Errorf("%w: account status=%d", ErrAccountRestricted, in.MerchantAccount.Status)
	}
	if in.MerchantAccount.AvailableBalance.LessThan(amt) {
		return nil, ErrInsufficientBalance
	}

	book := newLedgerBook(in.MerchantAccount)
	if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirDebit, BizPayoutFreeze, in.OrderNo, amt, "代付下单预冻结可用余额"); err != nil {
		return nil, err
	}
	if err := book.post(in.MerchantAccount.ID, PoolFrozen, DirCredit, BizPayoutFreeze, in.OrderNo, amt, "代付下单转入业务冻结池"); err != nil {
		return nil, err
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	return &PayoutFreezePlan{
		Deltas:        book.deltas,
		Entries:       book.entries,
		AfterMerchant: *book.accounts[in.MerchantAccount.ID],
	}, nil
}

// PlanPayoutSettle 计算代付终态结算计划（支持全额成功、明确失败解冻与部分成功两段式处理）。
// 资金安全铁律：若 outcome 为 UNKNOWN 或未知值，直接返回错误拒绝动账。
func PlanPayoutSettle(in PayoutSettleInput) (*PayoutSettlePlan, error) {
	outcome := strings.ToUpper(strings.TrimSpace(in.Outcome))
	if outcome == "UNKNOWN" {
		return nil, ErrUnknownOutcomeDeny
	}

	deduct := money.RoundAmount(in.DeductAmount)
	fee := money.RoundAmount(in.MerchantFee)
	unfreeze := money.RoundAmount(in.UnfreezeAmount)
	if deduct.IsNegative() || fee.IsNegative() || unfreeze.IsNegative() {
		return nil, fmt.Errorf("%w: negative settle amount", ErrInvalidAmount)
	}
	if fee.GreaterThan(deduct) {
		return nil, fmt.Errorf("%w: merchant_fee %s exceeds deduct_amount %s", ErrInvalidAmount, fee, deduct)
	}

	var bizType string
	switch outcome {
	case "SUCCESS":
		if deduct.LessThanOrEqual(decimal.Zero) || !unfreeze.IsZero() {
			return nil, fmt.Errorf("%w: SUCCESS requires deduct>0 and unfreeze=0", ErrInvalidAmount)
		}
		bizType = BizPayoutSettle
	case "FINAL_FAIL":
		if unfreeze.LessThanOrEqual(decimal.Zero) || !deduct.IsZero() {
			return nil, fmt.Errorf("%w: FINAL_FAIL requires unfreeze>0 and deduct=0", ErrInvalidAmount)
		}
		bizType = BizPayoutUnfreeze
	case "PARTIAL_SUCCESS":
		if deduct.IsZero() && unfreeze.IsZero() {
			return nil, fmt.Errorf("%w: PARTIAL_SUCCESS requires deduct>0 or unfreeze>0", ErrInvalidAmount)
		}
		bizType = BizPayoutPartial
	default:
		return nil, fmt.Errorf("%w: %q", ErrInvalidOutcome, in.Outcome)
	}

	totalRelease := money.RoundAmount(deduct.Add(unfreeze))
	if totalRelease.GreaterThan(in.Freeze.RemainAmount) || totalRelease.GreaterThan(in.MerchantAccount.FrozenBalance) {
		return nil, fmt.Errorf("%w: release=%s freeze_remain=%s account_frozen=%s",
			ErrInsufficientFrozen, totalRelease, in.Freeze.RemainAmount, in.MerchantAccount.FrozenBalance)
	}

	book := newLedgerBook(in.MerchantAccount, in.ClearingAccount, in.FeeAccount)

	// 1. 实扣成功部分（含本金入清算户 + 手续费入平台手续费户）
	if deduct.GreaterThan(decimal.Zero) {
		principal := money.RoundAmount(deduct.Sub(fee))
		if err := book.post(in.MerchantAccount.ID, PoolFrozen, DirDebit, bizType, in.OrderNo, deduct, "代付成功从冻结池实扣"); err != nil {
			return nil, err
		}
		if principal.GreaterThan(decimal.Zero) {
			if err := book.post(in.ClearingAccount.ID, PoolAvailable, DirCredit, bizType, in.OrderNo, principal, "代付出金本金入清算户"); err != nil {
				return nil, err
			}
		}
		if fee.GreaterThan(decimal.Zero) {
			if err := book.post(in.FeeAccount.ID, PoolAvailable, DirCredit, bizType, in.OrderNo, fee, "代付手续费收入"); err != nil {
				return nil, err
			}
		}
	}

	// 2. 解冻退回失败部分（frozen -> available）
	if unfreeze.GreaterThan(decimal.Zero) {
		if err := book.post(in.MerchantAccount.ID, PoolFrozen, DirDebit, bizType, in.OrderNo, unfreeze, "代付明确失败解冻资金"); err != nil {
			return nil, err
		}
		if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirCredit, bizType, in.OrderNo, unfreeze, "代付失败资金退回可用余额"); err != nil {
			return nil, err
		}
	}

	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}

	newDeducted := money.RoundAmount(in.Freeze.DeductedAmount.Add(deduct))
	newUnfrozen := money.RoundAmount(in.Freeze.UnfrozenAmount.Add(unfreeze))
	newRemain := money.RoundAmount(in.Freeze.RemainAmount.Sub(totalRelease))

	var newStatus int64
	switch {
	case newRemain.GreaterThan(decimal.Zero):
		newStatus = FreezeStatusPartial
	case newDeducted.GreaterThan(decimal.Zero) && newUnfrozen.GreaterThan(decimal.Zero):
		newStatus = FreezeStatusMixedComplete
	case newDeducted.GreaterThan(decimal.Zero):
		newStatus = FreezeStatusAllDeducted
	default:
		newStatus = FreezeStatusAllUnfrozen
	}

	return &PayoutSettlePlan{
		BizType:         bizType,
		NewUnfrozen:     newUnfrozen,
		NewDeducted:     newDeducted,
		NewRemain:       newRemain,
		NewFreezeStatus: newStatus,
		Deltas:          book.deltas,
		Entries:         book.entries,
		AfterMerchant:   *book.accounts[in.MerchantAccount.ID],
	}, nil
}

// PlanDisputeDeduct 计算退款/预拒付/正式拒付扣款计划：
// 优先从商户可用余额扣除本金与争议处理费；若余额不足且允许进入待补扣队列，则实扣可用余额并将缺口记为 PendingShortfall。
func PlanDisputeDeduct(in DisputeDeductInput) (*DisputeDeductPlan, error) {
	principal := money.RoundAmount(in.PrincipalAmount)
	fee := money.RoundAmount(in.FeeAmount)
	if principal.IsNegative() || fee.IsNegative() || principal.Add(fee).LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: principal=%s fee=%s", ErrInvalidAmount, in.PrincipalAmount, in.FeeAmount)
	}
	totalRequired := money.RoundAmount(principal.Add(fee))
	avail := in.MerchantAccount.AvailableBalance
	if avail.LessThan(totalRequired) && !in.AllowPendingDeduct {
		return nil, ErrInsufficientBalance
	}

	// 按先本金、后争议费的顺序尽量实扣可用余额
	deductPrincipal := money.RoundAmount(decimal.Min(avail, principal))
	remAvail := money.RoundAmount(avail.Sub(deductPrincipal))
	deductFee := money.RoundAmount(decimal.Min(remAvail, fee))
	deductTotal := money.RoundAmount(deductPrincipal.Add(deductFee))
	shortfall := money.RoundAmount(totalRequired.Sub(deductTotal))

	book := newLedgerBook(in.MerchantAccount, in.ClearingAccount, in.FeeAccount)
	if deductPrincipal.GreaterThan(decimal.Zero) {
		if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirDebit, BizDisputeDeduct, in.BizNo, deductPrincipal, "退款/拒付本金扣款"); err != nil {
			return nil, err
		}
		if err := book.post(in.ClearingAccount.ID, PoolAvailable, DirCredit, BizDisputeDeduct, in.BizNo, deductPrincipal, "退款/拒付本金入清算户"); err != nil {
			return nil, err
		}
	}
	if deductFee.GreaterThan(decimal.Zero) {
		if err := book.post(in.MerchantAccount.ID, PoolAvailable, DirDebit, BizDisputeDeduct, in.BizNo, deductFee, "退款/拒付处理费扣款"); err != nil {
			return nil, err
		}
		if err := book.post(in.FeeAccount.ID, PoolAvailable, DirCredit, BizDisputeDeduct, in.BizNo, deductFee, "退款/拒付处理费入平台户"); err != nil {
			return nil, err
		}
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}

	return &DisputeDeductPlan{
		DeductedPrincipal: deductPrincipal,
		DeductedFee:       deductFee,
		DeductedTotal:     deductTotal,
		PendingShortfall:  shortfall,
		Deltas:            book.deltas,
		Entries:           book.entries,
		AfterMerchant:     *book.accounts[in.MerchantAccount.ID],
	}, nil
}
