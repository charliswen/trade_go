// Package kernel 实现 ledger-rpc 的纯账务精算与复式分录编排引擎。
// 本包完全无外部 I/O 依赖，所有金额与费率计算严格使用 shopspring/decimal，
// 负责生成经数学守恒校验（VerifyBalanced）的六池变动与复式分录计划，供事务层原子落盘。
package kernel

import (
	"errors"
	"time"

	"github.com/shopspring/decimal"
)

// 主体类型常量（对应 t_account.owner_type）。
const (
	OwnerMerchant int64 = 1 // 直客商户
	OwnerAgent    int64 = 2 // 代理商
	OwnerPlatform int64 = 3 // 平台自有科目户
	OwnerReferrer int64 = 4 // 介绍人
)

// 资金池类型常量（对应 t_ledger_entry.pool_type）。
const (
	PoolAvailable      int64 = 1 // 可用余额（available_balance）
	PoolPending        int64 = 2 // 待结算在途余额（pending_balance）
	PoolFrozen         int64 = 3 // 业务冻结余额（frozen_balance）
	PoolRollingReserve int64 = 4 // 滚动保证金（rolling_reserve_balance）
	PoolFixedReserve   int64 = 5 // 人工定额保证金（fixed_reserve_balance）
	PoolAdvance        int64 = 6 // 已预支待归还负债（advance_balance）
)

// 分录方向常量（对应 t_ledger_entry.direction）。
const (
	DirCredit int64 = 1 // 增加（+）
	DirDebit  int64 = 2 // 减少（-）
)

// 账户状态常量（对应 t_account.status）。
const (
	AccountStatusNormal    int64 = 1 // 正常
	AccountStatusFreezeOut int64 = 2 // 冻结出金/只进不出
	AccountStatusFreezeAll int64 = 3 // 全冻结
	AccountStatusClosed    int64 = 4 // 已销户
)

// 子账户类型常量（对应 t_account.account_sub_type）。
const (
	SubTypeMain                = "MAIN"                  // 商户/代理/介绍人主托管户
	SubTypePlatformClearing    = "PLATFORM_CLEARING"     // 平台外部渠道清算往来户
	SubTypePlatformFee         = "PLATFORM_FEE"          // 平台手续费与争议费收入户
	SubTypePlatformAdvance     = "PLATFORM_ADVANCE"      // 平台预支垫资往来户
	SubTypePlatformFX          = "PLATFORM_FX"           // 平台汇兑户
	SubTypePlatformCommPayable = "PLATFORM_COMM_PAYABLE" // 平台应付代理/介绍人返佣户
)

// 账务业务事件类型常量（对应 t_ledger_journal.biz_type）。
const (
	BizPayinCredit         = "PAYIN_CREDIT"      // 代收成功入账
	BizPayoutFreeze        = "PAYOUT_FREEZE"     // 代付下单预冻结
	BizPayoutSettle        = "PAYOUT_SETTLE"     // 代付终态成功实扣
	BizPayoutUnfreeze      = "PAYOUT_UNFREEZE"   // 代付明确终态失败解冻退回
	BizPayoutPartial       = "PAYOUT_PARTIAL"    // 代付部分成功实扣/退回
	BizDisputeDeduct       = "DISPUTE_DEDUCT"    // 退款/预拒付/正式拒付扣款
	BizDisputeReverse      = "DISPUTE_REVERSE"   // 正式拒付胜诉/撤销反向退还本金
	BizSettleRelease       = "SETTLE_RELEASE"    // 待结算在途资金到期释放至可用余额
	BizReserveRelease      = "RESERVE_RELEASE"   // 滚动保证金到期释放至可用余额
	BizDepositCredit       = "DEPOSIT_CREDIT"    // 商户内充审核通过入账
	BizWithdrawFreeze      = "WITHDRAW_FREEZE"   // 商户提现下单预冻结
	BizWithdrawComplete    = "WITHDRAW_COMPLETE" // 商户提现打款完成实扣
	BizWithdrawUnfreeze    = "WITHDRAW_UNFREEZE" // 商户提现驳回/取消解冻
	BizManualAdjust        = "ADJUST"            // 人工调账审批入账
	BizFixedReserveHold    = "FIXED_HOLD"        // 定额保证金人工划转锁定
	BizFixedReserveRelease = "FIXED_RELEASE"     // 定额保证金人工释放
	BizAdvanceGrant        = "ADVANCE_GRANT"     // 人工预支发放
	BizManualFreeze        = "MANUAL_FREEZE"     // 人工/风控余额冻结
	BizManualUnfreeze      = "MANUAL_UNFREEZE"   // 人工/风控余额解冻
	BizMerchantTransfer     = "MERCHANT_TRANSFER"     // 商户间同币种余额互转
	BizCommissionPayout     = "COMMISSION_PAYOUT"     // 返佣周期结算单发放至托管可用余额
	BizPendingDeductCollect = "PENDING_DEDUCT_COLLECT" // 待补扣欠款手动/定时追缴
)

// IsFeePendingDeductSource 判断待补扣来源是否属于平台费用收入类（2:退款费; 3:预拒付费; 5:拒付费; 6:退款转争议补扣费）。
// 费用类欠款回款必须贷记 PLATFORM_FEE，本金类（1:退款本金; 4:拒付本金; 7:其他）贷记 PLATFORM_CLEARING。
func IsFeePendingDeductSource(sourceType int64) bool {
	return sourceType == 2 || sourceType == 3 || sourceType == 5 || sourceType == 6
}

// 返佣受益人类型常量（对应 t_ledger_commission_rule / plan / statement.beneficiary_type）。
const (
	BeneficiaryAgent    int64 = 1 // 代理
	BeneficiaryReferrer int64 = 2 // 介绍人
)

// 返佣计佣模式常量（对应 t_ledger_commission_rule.calc_mode）。
const (
	CommissionCalcSpread      int64 = 1 // 底价差价（商户手续费 - 底价费用）
	CommissionCalcRateFixed   int64 = 2 // 交易额固定比例 + 单笔固定额
	CommissionCalcProfitShare int64 = 3 // 平台毛利分成
)

// 返佣周期结算单状态常量（对应 t_ledger_commission_statement.status）。
const (
	StatementStatusPending   int64 = 1 // 待财务复核
	StatementStatusApproved  int64 = 2 // 已通过待打款
	StatementStatusPaid      int64 = 3 // 已入余额/已打款完结
	StatementStatusCarryOver int64 = 4 // 未达门槛滚存下期
	StatementStatusRejected  int64 = 5 // 已驳回/作废
)

// 节假日日历类型常量（对应 t_holiday_calendar.day_type）。
const (
	HolidayTypeOff     int64 = 1 // 法定节假日/休市
	HolidayTypeWorkday int64 = 2 // 调休工作日
)

// 对账批次状态常量（对应 t_ledger_reconcile_batch.status）。
const (
	ReconcileBatchRunning  int64 = 1 // 对账中
	ReconcileBatchBalanced int64 = 2 // 平账
	ReconcileBatchHasDiff  int64 = 3 // 有差异
	ReconcileBatchResolved int64 = 4 // 差异已处理
	ReconcileBatchFailed   int64 = 5 // 执行失败
)

// 对账差错处置状态常量（对应 t_ledger_reconcile_diff.handle_status）。
const (
	ReconcileDiffPending  int64 = 1 // 待处理
	ReconcileDiffHandling int64 = 2 // 补单/调账中
	ReconcileDiffResolved int64 = 3 // 已平账
	ReconcileDiffIgnored  int64 = 4 // 挂账忽略
)

// 冻结类型常量（对应 t_ledger_freeze_record.freeze_type）。
const (
	FreezeTypePayout   int64 = 1 // 代付业务冻结（禁止人工解冻）
	FreezeTypeDispute  int64 = 2 // 拒付业务冻结（禁止人工解冻）
	FreezeTypeRefund   int64 = 3 // 退款业务冻结（禁止人工解冻）
	FreezeTypeManual   int64 = 4 // 风控/人工冻结（允许人工解冻）
	FreezeTypeWithdraw int64 = 5 // 提现申请预冻结（禁止人工解冻，仅提现驳回/取消时系统解冻）
)

// 冻结台账状态常量（对应 t_ledger_freeze_record.status）。
const (
	FreezeStatusActive        int64 = 1 // 冻结中
	FreezeStatusPartial       int64 = 2 // 部分处理
	FreezeStatusAllUnfrozen   int64 = 3 // 已全部解冻
	FreezeStatusAllDeducted   int64 = 4 // 已全部扣减
	FreezeStatusMixedComplete int64 = 5 // 混合完结（部分实扣 + 部分解冻）
)

// 结算周期类型常量（对应 t_account_policy.settle_cycle_type）。
const (
	SettleCycleDN   int64 = 1 // D+N 自然日结算
	SettleCycleTN   int64 = 2 // T+N 工作日结算
	SettleCycleReal int64 = 3 // 实时 T+0 入可用余额
)

// 标准账务内核错误。
var (
	ErrInvalidAmount         = errors.New("ledger: invalid amount")
	ErrInvalidOutcome        = errors.New("ledger: invalid payout outcome")
	ErrUnknownOutcomeDeny    = errors.New("ledger: UNKNOWN payout outcome MUST NOT mutate balance")
	ErrAccountRestricted     = errors.New("ledger: account status does not allow operation")
	ErrInsufficientBalance   = errors.New("ledger: insufficient available balance")
	ErrInsufficientFrozen    = errors.New("ledger: insufficient frozen balance")
	ErrUnbalancedEntries     = errors.New("ledger: double-entry entries are not balanced")
	ErrSelfApprovalDeny      = errors.New("ledger: maker-checker violation: reviewer cannot be applicant")
	ErrInvalidPoolType       = errors.New("ledger: invalid pool type")
	ErrInvalidDirection      = errors.New("ledger: invalid direction")
	ErrAdvanceDisabled       = errors.New("ledger: advance is disabled for account")
	ErrAdvanceLimitExceed    = errors.New("ledger: advance amount exceeds limit")
	ErrSameAccountTransfer   = errors.New("ledger: cannot transfer to same account")
	ErrCurrencyMismatch      = errors.New("ledger: currency mismatch")
	ErrInvalidHoliday          = errors.New("ledger: invalid holiday calendar entry")
	ErrInvalidCommissionRule   = errors.New("ledger: invalid commission rule")
	ErrInvalidCommissionPlan   = errors.New("ledger: invalid commission plan")
	ErrNonManualFreezeDeny     = errors.New("ledger: only manual/risk freeze (freeze_type=4) can be manually unfrozen")
	ErrSubLedgerPoolAdjustDeny = errors.New("ledger: direct manual adjust is restricted to available pool to preserve sub-ledger consistency")
	ErrAccountHasBalance       = errors.New("ledger: cannot close account with non-zero pool balance or open pending deducts")
)

// AccountState 表示已加行锁（FOR UPDATE）的账户六池余额快照。
type AccountState struct {
	ID                    int64
	AccountNo             string
	OwnerType             int64
	OwnerID               int64
	AccountSubType        string
	Currency              string
	Status                int64
	AvailableBalance      decimal.Decimal
	PendingBalance        decimal.Decimal
	FrozenBalance         decimal.Decimal
	RollingReserveBalance decimal.Decimal
	FixedReserveBalance   decimal.Decimal
	AdvanceBalance        decimal.Decimal
}

// Clone 深拷贝账户快照，用于纯精算推演而不污染输入状态。
func (a AccountState) Clone() AccountState { return a }

// PoolBalance 读取指定资金池当前余额。
func (a AccountState) PoolBalance(pool int64) decimal.Decimal {
	switch pool {
	case PoolAvailable:
		return a.AvailableBalance
	case PoolPending:
		return a.PendingBalance
	case PoolFrozen:
		return a.FrozenBalance
	case PoolRollingReserve:
		return a.RollingReserveBalance
	case PoolFixedReserve:
		return a.FixedReserveBalance
	case PoolAdvance:
		return a.AdvanceBalance
	default:
		return decimal.Zero
	}
}

// PolicySnapshot 表示商户账户的结算、保证金与预支策略快照。
type PolicySnapshot struct {
	SettleCycleType       int64           // 1:D+N 2:T+N 3:实时T+0
	SettleDays            uint32          // 结算天数 N
	RollingReserveEnabled bool            // 是否启用滚动保证金
	RollingReserveRate    decimal.Decimal // 滚保计提比例
	RollingReserveDays    uint32          // 滚保锁定天数
	RollingReserveCap     decimal.Decimal // 滚保封顶上限（0 不限）
	FixedReserveTarget    decimal.Decimal // 人工定额保证金目标金额
	FixedReserveAutoFill  bool            // 入账时是否自动按缺口补足定额保证金
	AdvanceEnabled        bool            // 是否允许预支
	AdvanceLimit          decimal.Decimal // 预支额度上限（0 表示不限）
	AdvanceAutoRepay      bool            // 入账时是否优先自动抵扣已预支金额
	WarnBalance           decimal.Decimal // 可用余额低水位预警阈值
	WithdrawFeeType       int64           // 提现手续费类型（1:单笔固定; 2:比例; 3:比例+固定）
	WithdrawFeeRate       decimal.Decimal // 提现比例手续费
	WithdrawFeeFixed      decimal.Decimal // 提现单笔固定手续费
	WithdrawFxMarkup      decimal.Decimal // 提现汇率上浮比例
}

// DefaultPolicy 返回账户未显式配置 t_account_policy 时的默认策略（实时 T+0，无滚保/定额/预支）。
func DefaultPolicy() PolicySnapshot {
	return PolicySnapshot{
		SettleCycleType: SettleCycleReal,
		SettleDays:      0,
	}
}

// PendingDeductSnapshot 表示一条待补扣队列记录快照（按 created_at ASC 排序）。
type PendingDeductSnapshot struct {
	ID           int64
	DeductNo     string
	SourceType   int64
	RemainAmount decimal.Decimal
}

// AdvanceSnapshot 表示一条未结清预支台账记录快照（按 created_at ASC 排序）。
type AdvanceSnapshot struct {
	ID           int64
	AdvanceNo    string
	RemainAmount decimal.Decimal
}

// FreezeSnapshot 表示一条业务冻结台账快照（对应 t_ledger_freeze_record）。
type FreezeSnapshot struct {
	ID             int64
	FreezeNo       string
	FreezeAmount   decimal.Decimal
	UnfrozenAmount decimal.Decimal
	DeductedAmount decimal.Decimal
	RemainAmount   decimal.Decimal
	Status         int64
}

// EntryLeg 表示单条待落盘的复式分录明细（对应 t_ledger_entry）。
type EntryLeg struct {
	AccountID     int64
	OwnerType     int64
	OwnerID       int64
	AccountSub    string
	Currency      string
	PoolType      int64
	Direction     int64 // 1:增加 2:减少
	BizType       string
	BizNo         string
	Amount        decimal.Decimal
	BalanceBefore decimal.Decimal
	BalanceAfter  decimal.Decimal
	Remark        string
}

// AccountDelta 汇总单个账户在本笔事务内 6 个资金池的净变动值（正加负减）。
type AccountDelta struct {
	AccountID           int64
	OwnerType           int64
	AvailableDelta      decimal.Decimal
	PendingDelta        decimal.Decimal
	FrozenDelta         decimal.Decimal
	RollingReserveDelta decimal.Decimal
	FixedReserveDelta   decimal.Decimal
	AdvanceDelta        decimal.Decimal
}

// PendingDeductApply 记录瀑布阶段 1 对某条待补扣单的实际抵扣结果。
type PendingDeductApply struct {
	ID             int64
	DeductNo       string
	AppliedAmount  decimal.Decimal
	NewRemain      decimal.Decimal
	FullyCompleted bool
}

// AdvanceRepayApply 记录瀑布阶段 2 对某条预支单的实际归还结果。
type AdvanceRepayApply struct {
	ID             int64
	AdvanceNo      string
	RepaidAmount   decimal.Decimal
	NewRemain      decimal.Decimal
	FullyCompleted bool
}

// PayinCreditInput 封装代收入账精算所需的全部输入。
type PayinCreditInput struct {
	OrderNo         string
	Currency        string
	OrderAmount     decimal.Decimal
	MerchantFee     decimal.Decimal
	Now             time.Time
	MerchantAccount AccountState
	ClearingAccount AccountState
	FeeAccount      AccountState
	AdvanceAccount  AccountState
	Policy           PolicySnapshot
	HolidayOverrides map[string]int64        // T+N 工作日结算所需的节假日覆盖表（YYYY-MM-DD -> 1休市/2调休工作日）
	PendingDeducts   []PendingDeductSnapshot // 按 created_at ASC
	OpenAdvances     []AdvanceSnapshot       // 按 created_at ASC
}

// PayinCreditPlan 是代收入账的完整不可变记账计划。
type PayinCreditPlan struct {
	NetCreditAmount      decimal.Decimal // 扣费及滚保后进入可用/待结算的净额
	RollingReserveAmount decimal.Decimal // 本次计提滚动保证金额
	PendingDeductTotal   decimal.Decimal // 瀑布1：补扣欠款总额
	AdvanceRepaidTotal   decimal.Decimal // 瀑布2：自动归还预支总额
	FixedReserveFilled   decimal.Decimal // 瀑布3：自动补足定额保证金额
	SettleToPending      bool            // true=入待结算(T+N)，false=实时入可用(T+0)
	SettleAt             time.Time       // T+N 预计结算时间（UTC）
	RollingReleaseAt     time.Time       // 滚动保证金到期释放时间（UTC）
	PendingDeductApplies []PendingDeductApply
	AdvanceRepayApplies  []AdvanceRepayApply
	Deltas               map[int64]*AccountDelta
	Entries              []EntryLeg
	AfterMerchant        AccountState
}

// PayoutFreezeInput 封装代付预冻结输入。
type PayoutFreezeInput struct {
	OrderNo         string
	Currency        string
	FreezeAmount    decimal.Decimal
	MerchantAccount AccountState
}

// PayoutFreezePlan 是代付预冻结的记账计划。
type PayoutFreezePlan struct {
	Deltas        map[int64]*AccountDelta
	Entries       []EntryLeg
	AfterMerchant AccountState
}

// PayoutSettleInput 封装代付终态结算输入。
type PayoutSettleInput struct {
	OrderNo         string
	Currency        string
	Outcome         string // SUCCESS / FINAL_FAIL / PARTIAL_SUCCESS
	DeductAmount    decimal.Decimal
	MerchantFee     decimal.Decimal
	UnfreezeAmount  decimal.Decimal
	MerchantAccount AccountState
	ClearingAccount AccountState
	FeeAccount      AccountState
	Freeze          FreezeSnapshot
}

// PayoutSettlePlan 是代付终态结算的记账计划。
type PayoutSettlePlan struct {
	BizType         string // PAYOUT_SETTLE / PAYOUT_UNFREEZE / PAYOUT_PARTIAL
	NewUnfrozen     decimal.Decimal
	NewDeducted     decimal.Decimal
	NewRemain       decimal.Decimal
	NewFreezeStatus int64
	Deltas          map[int64]*AccountDelta
	Entries         []EntryLeg
	AfterMerchant   AccountState
}

// DepositWaterfallInput 封装商户内充审核入账并触发三级自动抵扣瀑布所需的输入。
type DepositWaterfallInput struct {
	DepositNo       string
	CreditAmount    decimal.Decimal
	MerchantAccount AccountState
	ClearingAccount AccountState
	FeeAccount      AccountState
	AdvanceAccount  AccountState
	Policy          PolicySnapshot
	PendingDeducts  []PendingDeductSnapshot
	OpenAdvances    []AdvanceSnapshot
}

// WaterfallCreditPlan 返回附带三级自动抵扣瀑布结果（待补扣 -> 预支归还 -> 定额保补足）的通用入账/释放计划。
type WaterfallCreditPlan struct {
	Deltas               map[int64]*AccountDelta
	Entries              []EntryLeg
	AfterMerchant        AccountState
	PendingDeductApplies []PendingDeductApply
	PendingDeductTotal   decimal.Decimal
	AdvanceRepayApplies  []AdvanceRepayApply
	AdvanceRepaidTotal   decimal.Decimal
	FixedReserveFilled   decimal.Decimal
}

// PoolReleaseInput 封装待结算在途资金（PoolPending）或滚动保证金（PoolRollingReserve）到期释放至可用余额的输入。
type PoolReleaseInput struct {
	BizType         string // BizSettleRelease 或 BizReserveRelease
	BizNo           string
	SourcePool      int64 // PoolPending(2) 或 PoolRollingReserve(4)
	ReleaseAmount   decimal.Decimal
	MerchantAccount AccountState
	ClearingAccount AccountState
	FeeAccount      AccountState
	AdvanceAccount  AccountState
	Policy          PolicySnapshot
	PendingDeducts  []PendingDeductSnapshot
	OpenAdvances    []AdvanceSnapshot
}

// PendingDeductCollectInput 封装从商户可用余额主动追缴单笔待补扣欠款的输入。
type PendingDeductCollectInput struct {
	DeductNo        string
	SourceType      int64
	CollectAmount   decimal.Decimal
	MerchantAccount AccountState
	ClearingAccount AccountState
	FeeAccount      AccountState
}

// PendingDeductCollectPlan 返回单笔待补扣追缴的复式分录计划。
type PendingDeductCollectPlan struct {
	CollectedAmount decimal.Decimal
	Deltas          map[int64]*AccountDelta
	Entries         []EntryLeg
	AfterMerchant   AccountState
}

// DisputeReverseInput 封装正式拒付胜诉/撤销反向退还商户本金的输入。
type DisputeReverseInput struct {
	BizNo           string
	PrincipalAmount decimal.Decimal
	MerchantAccount AccountState
	ClearingAccount AccountState
}

// DisputeReversePlan 返回拒付胜诉/撤销反向退还商户本金的复式分录计划。
type DisputeReversePlan struct {
	Deltas        map[int64]*AccountDelta
	Entries       []EntryLeg
	AfterMerchant AccountState
}

// DisputeDeductInput 封装退款/预拒付/正式拒付扣款输入。
type DisputeDeductInput struct {
	BizNo              string
	Currency           string
	PrincipalAmount    decimal.Decimal
	FeeAmount          decimal.Decimal
	AllowPendingDeduct bool
	MerchantAccount    AccountState
	ClearingAccount    AccountState
	FeeAccount         AccountState
}

// DisputeDeductPlan 是退款/拒付扣款与不足转待补扣的记账计划。
type DisputeDeductPlan struct {
	DeductedPrincipal decimal.Decimal
	DeductedFee       decimal.Decimal
	DeductedTotal     decimal.Decimal
	PendingShortfall  decimal.Decimal // 余额不足转入 t_ledger_pending_deduct 的缺口金额
	Deltas            map[int64]*AccountDelta
	Entries           []EntryLeg
	AfterMerchant     AccountState
}

// 提现手续费计算类型常量（对应 t_account_policy.withdraw_fee_type）。
const (
	WithdrawFeeFixed     int64 = 1 // 单笔固定
	WithdrawFeeRate      int64 = 2 // 纯比例
	WithdrawFeeRateFixed int64 = 3 // 比例 + 固定
)

// OpsPlan 为资金运营类动账（内充/提现/调账/定额保/预支/人工冻结/互转）的统一复式记账计划。
type OpsPlan struct {
	BizType      string
	Deltas       map[int64]*AccountDelta
	Entries      []EntryLeg
	AfterPrimary AccountState
	AfterCounter AccountState
}

// WithdrawQuoteInput 封装提现手续费与兑换汇率精算输入。
type WithdrawQuoteInput struct {
	Currency       string
	PayoutCurrency string
	ApplyAmount    decimal.Decimal
	BaseFxRate     decimal.Decimal
	FxMarkupRate   decimal.Decimal
	OverrideFxRate decimal.Decimal
	FeeType        int64
	FeeRate        decimal.Decimal
	FeeFixed       decimal.Decimal
	OverrideFee    decimal.Decimal
	HasOverrideFee bool
}

// WithdrawQuoteResult 返回提现手续费、净出金金额、成交汇率与实际转出金额。
type WithdrawQuoteResult struct {
	FeeAmount    decimal.Decimal
	NetAmount    decimal.Decimal
	BaseFxRate   decimal.Decimal
	FxMarkupRate decimal.Decimal
	ExecRate     decimal.Decimal
	PayoutAmount decimal.Decimal
}

// DepositCreditInput 封装商户内充审核通过入账输入。
type DepositCreditInput struct {
	DepositNo       string
	CreditAmount    decimal.Decimal
	MerchantAccount AccountState
	ClearingAccount AccountState
}

// WithdrawFreezeInput 封装商户提现下单预冻结输入。
type WithdrawFreezeInput struct {
	WithdrawNo      string
	ApplyAmount     decimal.Decimal
	MerchantAccount AccountState
}

// WithdrawCompleteInput 封装商户提现打款完成实扣输入（本金入清算户、手续费拆入平台手续费户）。
type WithdrawCompleteInput struct {
	WithdrawNo      string
	ApplyAmount     decimal.Decimal
	FeeAmount       decimal.Decimal
	MerchantAccount AccountState
	ClearingAccount AccountState
	FeeAccount      AccountState
}

// WithdrawUnfreezeInput 封装商户提现驳回/取消全额解冻输入。
type WithdrawUnfreezeInput struct {
	WithdrawNo      string
	UnfreezeAmount  decimal.Decimal
	MerchantAccount AccountState
}

// ManualAdjustInput 封装强制双人复核（Maker-Checker）的人工调账入账输入。
type ManualAdjustInput struct {
	AdjustNo        string
	PoolType        int64
	Direction       int64
	Amount          decimal.Decimal
	ApplicantID     uint64
	ReviewerID      uint64
	TargetAccount   AccountState
	ClearingAccount AccountState
	AdvanceAccount  AccountState
}

// FixedReserveOpInput 封装定额保证金人工划转（Action=1）与释放（Action=2）输入。
type FixedReserveOpInput struct {
	ReserveNo       string
	Action          int32 // 1:划转锁定(available->fixed_reserve); 2:释放(fixed_reserve->available)
	Amount          decimal.Decimal
	MerchantAccount AccountState
}

// AdvanceGrantInput 封装人工预支发放输入。
type AdvanceGrantInput struct {
	AdvanceNo       string
	Amount          decimal.Decimal
	Policy          PolicySnapshot
	MerchantAccount AccountState
	AdvanceAccount  AccountState
}

// ManualFreezeOpInput 封装人工/风控冻结（Action=1）与解冻（Action=2）输入。
type ManualFreezeOpInput struct {
	FreezeNo        string
	Action          int32 // 1:冻结(available->frozen); 2:解冻(frozen->available)
	Amount          decimal.Decimal
	MerchantAccount AccountState
}

// MerchantTransferInput 封装商户间同币种可用余额互转输入。
type MerchantTransferInput struct {
	TransferNo  string
	Amount      decimal.Decimal
	FromAccount AccountState
	ToAccount   AccountState
}

// HolidayEntry 表示校验规范化后的单条节假日日历记录。
type HolidayEntry struct {
	CountryCode string
	Date        time.Time
	DayType     int64
	Name        string
}

// CommissionRuleInput 封装返佣费率规则的数值参数快照。
type CommissionRuleInput struct {
	CalcMode        int64
	BaseFeeRate     decimal.Decimal
	BaseFixedFee    decimal.Decimal
	CommRate        decimal.Decimal
	CommFixedAmount decimal.Decimal
	MinCommAmount   decimal.Decimal
	MaxCommAmount   decimal.Decimal
}

// CommissionCalcInput 封装单笔交易佣金试算输入。
type CommissionCalcInput struct {
	Rule        CommissionRuleInput
	OrderAmount decimal.Decimal
	MerchantFee decimal.Decimal
	GrossProfit decimal.Decimal
}

// CommissionCalcResult 返回单笔交易计提佣金与模式1底价成本快照。
type CommissionCalcResult struct {
	CommissionAmount decimal.Decimal
	BaseFeeAmount    decimal.Decimal
}

// CommissionPlanSpec 封装定时返佣结算方案的核心规则参数。
type CommissionPlanSpec struct {
	BeneficiaryType int64
	SettleCycle     int64
	SettleDay       uint32
	SettleTime      string
	SettleTimezone  string
	MinPayoutAmount decimal.Decimal
	PayoutMode      int64
	AutoApprove     bool
}

// StatementSummaryInput 封装周期返佣结算单净额与滚存判定输入。
type StatementSummaryInput struct {
	CarryOverIn        decimal.Decimal
	GrossComm          decimal.Decimal
	Clawback           decimal.Decimal // 正数表示倒扣总额
	ManualAdjust       decimal.Decimal
	MinPayoutThreshold decimal.Decimal
}

// StatementSummaryResult 返回结算单净应付额、滚存判定及初始状态。
type StatementSummaryResult struct {
	NetPayable      decimal.Decimal
	CarryOverOut    decimal.Decimal
	PayoutAmount    decimal.Decimal
	ShouldCarryOver bool
	InitialStatus   int64
}

// CommissionPayoutInput 封装周期返佣结算单发放至受益人托管可用余额的记账输入。
type CommissionPayoutInput struct {
	StatementNo        string
	PayoutAmount       decimal.Decimal
	BeneficiaryAccount AccountState
	CommPayableAccount AccountState
}

// NagerHolidayItem 表示 Nager.Date 接口返回的单条法定节假日 JSON 记录。
type NagerHolidayItem struct {
	Date      string `json:"date"`
	LocalName string `json:"localName"`
	Name      string `json:"name"`
	Global    bool   `json:"global"`
}
