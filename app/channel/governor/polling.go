package governor

import "github.com/shopspring/decimal"

// PollingAccountConfig 描述单个通道子商户账号（t_channel_account）的余额水位轮循配置。
// 资金安全与流动性设计目标：
//   - 代收高水位拦截：余额 >= polling_max 或显式开启 polling_force_drain 时，暂停该账号代收分配，防止上游单户沉淀资金过高；
//   - 代付优先消水：当账号自身处于高水位/强消水状态，或有代收账号将其配置为 linked_payout_account_id 且该代收账号触发消水时，
//     在代付路由中优先调度此账户出款以快速压低上游沉淀余额；
//   - 代付低水位保护：当配置了 polling_min > 0 且出款后余额将低于底线（available - amount < polling_min）时，保护性跳过该账号，
//     防止把渠道底仓打穿影响后续退款/拒付扣款。
type PollingAccountConfig struct {
	AccountID             int64
	PollingMin            decimal.Decimal // 最低水位底线（代付保留底线，0 表示不限制）
	PollingMax            decimal.Decimal // 最高水位上限（代收达上限自动切走，0 表示不限制）
	PollingRoundLimit     decimal.Decimal // 单轮累计切量金额上限（0 表示不限制）
	ForceDrain            bool            // 代付强制优先消水开关
	LinkedPayoutAccountID int64           // 代收账户关联的同上游代付账户 ID
}

// PollingDecision 表示水位轮循评估引擎对当前候选账号的路由动作裁决。
type PollingDecision struct {
	SkipPayin         bool   // 代收业务是否应跳过此账号
	SkipPayout        bool   // 代付业务是否应跳过此账号
	PreferDrainPayout bool   // 代付业务是否应提升为优先消水候选
	Reason            string // 裁决原因（便于日志与监控观测）
}

// IsAccountDraining 判断一个账号自身是否处于需要「暂停代收 / 优先代付消水」的高水位状态。
func IsAccountDraining(cfg PollingAccountConfig, hasBalance bool, available decimal.Decimal) bool {
	if cfg.ForceDrain {
		return true
	}
	if cfg.PollingMax.IsPositive() && hasBalance && available.GreaterThanOrEqual(cfg.PollingMax) {
		return true
	}
	return false
}

// EvaluateWaterLevelPolling 依据账号水位配置、当前可用余额快照、单轮已切量以及是否被高水位代收户关联消水，
// 输出纯内存、确定性的水位轮循路由裁决（全链路零 float64）。
func EvaluateWaterLevelPolling(
	bizType int64,
	cfg PollingAccountConfig,
	hasBalance bool,
	available decimal.Decimal,
	orderAmount decimal.Decimal,
	roundUsed decimal.Decimal,
	linkedFromDrainingPayin bool,
) PollingDecision {
	// 1. 单轮累计切量上限检查（代收与代付均适用）
	if cfg.PollingRoundLimit.IsPositive() && orderAmount.IsPositive() {
		if roundUsed.Add(orderAmount).GreaterThan(cfg.PollingRoundLimit) {
			if bizType == 1 {
				return PollingDecision{SkipPayin: true, Reason: "polling_round_limit_exceeded"}
			}
			return PollingDecision{SkipPayout: true, Reason: "polling_round_limit_exceeded"}
		}
	}

	// 2. 代收业务：命中强制消水或可用余额达到最高水位上限 -> 暂停代收分配
	if bizType == 1 {
		if cfg.ForceDrain {
			return PollingDecision{SkipPayin: true, Reason: "force_drain_enabled"}
		}
		if cfg.PollingMax.IsPositive() && hasBalance && available.GreaterThanOrEqual(cfg.PollingMax) {
			return PollingDecision{SkipPayin: true, Reason: "balance_reached_polling_max"}
		}
		return PollingDecision{}
	}

	// 3. 代付业务：先校验最低保留水位底线，再判定是否命中优先消水
	if bizType == 2 {
		if cfg.PollingMin.IsPositive() && hasBalance {
			projected := available
			if orderAmount.IsPositive() {
				projected = available.Sub(orderAmount)
			}
			if available.LessThanOrEqual(cfg.PollingMin) || projected.LessThan(cfg.PollingMin) {
				return PollingDecision{SkipPayout: true, Reason: "balance_below_polling_min"}
			}
		}
		if IsAccountDraining(cfg, hasBalance, available) || linkedFromDrainingPayin {
			return PollingDecision{PreferDrainPayout: true, Reason: "priority_drain_payout"}
		}
	}
	return PollingDecision{}
}
