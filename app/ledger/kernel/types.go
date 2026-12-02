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
	AccountStatusNormal       int64 = 1 // 正常
	AccountStatusFreezeOut    int64 = 2 // 冻结出金/只进不出
	AccountStatusFreezeAll    int64 = 3 // 全冻结
	AccountStatusClosed       int64 = 4 // 已销户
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
	BizPayinCredit    = "PAYIN_CREDIT"    // 代收成功入账
	BizPayoutFreeze   = "PAYOUT_FREEZE"   // 代付下单预冻结
	BizPayoutSettle   = "PAYOUT_SETTLE"   // 代付终态成功实扣
	BizPayoutUnfreeze = "PAYOUT_UNFREEZE" // 代付明确终态失败解冻退回
	BizPayoutPartial  = "PAYOUT_PARTIAL"  // 代付部分成功实扣/退回
	BizDisputeDeduct  = "DISPUTE_DEDUCT"  // 退款/预拒付/正式拒付扣款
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
	ErrInvalidAmount       = errors.New("ledger: invalid amount")
	ErrInvalidOutcome      = errors.New("ledger: invalid payout outcome")
	ErrUnknownOutcomeDeny  = errors.New("ledger: UNKNOWN payout outcome MUST NOT mutate balance")
	ErrAccountRestricted   = errors.New("ledger: account status does not allow operation")
	ErrInsufficientBalance = errors.New("ledger: insufficient available balance")
	ErrInsufficientFrozen  = errors.New("ledger: insufficient frozen balance")
	ErrUnbalancedEntries   = errors.New("ledger: double-entry entries are not balanced")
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
	AdvanceAutoRepay      bool            // 入账时是否优先自动抵扣已预支金额
	WarnBalance           decimal.Decimal // 可用余额低水位预警阈值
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
	OrderNo          string
	Currency         string
	OrderAmount      decimal.Decimal
	MerchantFee      decimal.Decimal
	Now              time.Time
	MerchantAccount  AccountState
	ClearingAccount  AccountState
	FeeAccount       AccountState
	AdvanceAccount   AccountState
	Policy           PolicySnapshot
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
