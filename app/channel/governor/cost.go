package governor

import (
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/pkg/money"
)

// 通道成本费用场景常量（与 t_channel_cost_rule.fee_scene 严格对齐）。
const (
	FeeSceneSuccessTx  int64 = 1 // 成功交易成本
	FeeSceneFailedTx   int64 = 2 // 失败交易成本
	FeeSceneRefund     int64 = 3 // 退款成本
	FeeScenePreDispute int64 = 4 // 预拒付成本
	FeeSceneDispute    int64 = 5 // 正式拒付成本
	FeeScene3DS        int64 = 6 // 3DS 验证成本
	FeeScenePreauth    int64 = 7 // 预授权/请款成本
	FeeSceneRebate     int64 = 8 // 渠道返佣（利润加项）
)

// 成本规则阶梯维度常量（与 t_channel_cost_rule.tier_type 严格对齐）。
const (
	TierTypeNone        int64 = 0 // 不限阶梯
	TierTypeSingleAmt   int64 = 1 // 按单笔交易金额阶梯
	TierTypeDailyVolume int64 = 2 // 按日累计交易量阶梯
	TierTypeMonthVolume int64 = 3 // 按月累计交易量阶梯
)

// 计费模式常量（与 t_channel_cost_rule.calc_mode 严格对齐）。
const (
	CalcModeRateOnly  int64 = 1 // 纯比例：amount * rate
	CalcModeFixedOnly int64 = 2 // 单笔固定：fixed_fee
	CalcModeMixed     int64 = 3 // 比例 + 固定：amount * rate + fixed_fee
)

// CostRuleSpec 描述一条启用中的上游通道成本或返佣规则（对应 t_channel_cost_rule）。
type CostRuleSpec struct {
	RuleID           int64
	RuleCode         string
	ChannelProductID int64
	ChannelAccountID int64
	ChannelCode      string
	BizType          int64
	FeeScene         int64
	CardScope        int64           // 0:不限; 1:本地卡; 2:跨境卡
	IsCommercial     int64           // -1:不限; 0:个人卡; 1:商务卡
	TierType         int64           // 0:不限; 1:单笔; 2:日累计; 3:月累计
	TierMinAmount    decimal.Decimal // 0 不限
	TierMaxAmount    decimal.Decimal // 0 不限
	CalcMode         int64           // 1:纯比例; 2:单笔固定; 3:比例+固定
	Rate             decimal.Decimal // 比例费率（如 0.025 = 2.5%）
	FixedFee         decimal.Decimal // 单笔固定费用
	MinFee           decimal.Decimal // 单笔封底（0 不限）
	MaxFee           decimal.Decimal // 单笔封顶（0 不限）
	FeeCurrency      string          // 空则跟随交易币种
	Priority         int64           // 越小越优先
	EffectiveAt      time.Time       // 生效时间 UTC
	ExpiredAt        *time.Time      // nil 表示长期有效
}

// CostCalcInput 描述一次通道成本精确试算的交易上下文。
type CostCalcInput struct {
	ChannelCode      string
	ChannelAccountID int64
	ChannelProductID int64
	BizType          int64
	FeeScene         int64           // 默认 1（成功交易成本）
	CardScope        int64           // 0:不限; 1:本地卡; 2:跨境卡
	IsCommercial     int64           // -1:不限; 0:个人卡; 1:商务卡
	Currency         string          // 交易币种
	Amount           decimal.Decimal // 单笔交易金额
	DailyVolume      decimal.Decimal // 当日累计交易量（用于 TierType=2）
	MonthlyVolume    decimal.Decimal // 当月累计交易量（用于 TierType=3）
	At               time.Time       // 计费基准时刻 UTC（零值默认当前 UTC）
}

// CostCalcResult 描述命中成本规则并完成封底/封顶与 6 位小数精度舍入后的最终结果。
type CostCalcResult struct {
	Matched     bool
	RuleID      int64
	RuleCode    string
	FeeScene    int64
	CalcMode    int64
	Rate        decimal.Decimal
	FixedFee    decimal.Decimal
	RawFee      decimal.Decimal // 封底/封顶前的原始费用
	FeeAmount   decimal.Decimal // 最终成本/返佣金额（6 位小数，对齐 DECIMAL(20,6)）
	FeeCurrency string
	IsRebate    bool // true 表示 FeeScene=8 上游返佣
}

// ValidateCostRuleSpec 校验通道成本规则合法性，防止负数费率、倒挂阶梯或封底大于封顶写入数据库。
func ValidateCostRuleSpec(r CostRuleSpec) error {
	if r.BizType != 1 && r.BizType != 2 {
		return fmt.Errorf("governor: cost rule biz_type must be 1 or 2")
	}
	if r.FeeScene < FeeSceneSuccessTx || r.FeeScene > FeeSceneRebate {
		return fmt.Errorf("governor: invalid cost fee_scene %d", r.FeeScene)
	}
	if r.CalcMode < CalcModeRateOnly || r.CalcMode > CalcModeMixed {
		return fmt.Errorf("governor: invalid cost calc_mode %d", r.CalcMode)
	}
	if r.Rate.IsNegative() || r.Rate.GreaterThan(decimal.NewFromInt(1)) {
		return fmt.Errorf("governor: cost rate must be between 0 and 1")
	}
	if r.FixedFee.IsNegative() || r.MinFee.IsNegative() || r.MaxFee.IsNegative() {
		return fmt.Errorf("governor: cost fixed_fee, min_fee, max_fee cannot be negative")
	}
	if r.MaxFee.IsPositive() && r.MinFee.GreaterThan(r.MaxFee) {
		return fmt.Errorf("governor: cost min_fee cannot exceed max_fee")
	}
	if r.TierMinAmount.IsNegative() || r.TierMaxAmount.IsNegative() {
		return fmt.Errorf("governor: tier amounts cannot be negative")
	}
	if r.TierMaxAmount.IsPositive() && r.TierMinAmount.GreaterThan(r.TierMaxAmount) {
		return fmt.Errorf("governor: tier_min_amount cannot exceed tier_max_amount")
	}
	if r.ExpiredAt != nil && !r.EffectiveAt.IsZero() && !r.ExpiredAt.After(r.EffectiveAt) {
		return fmt.Errorf("governor: expired_at must be after effective_at")
	}
	return nil
}

// CalculateChannelCost 按最精准维度匹配通道成本规则并完成全 decimal 精确计费（零 float64）：
//   - 生效时间校验：EffectiveAt <= At < ExpiredAt；
//   - 精确度优先级：指定产品(3) > 指定 MID 账号(2) > 通道通用(1) -> 卡片属性精准度 -> Priority ASC -> RuleID ASC；
//   - 封底(MinFee)与封顶(MaxFee)按顺序约束，最终结果四舍五入至 DECIMAL(20,6)。
func CalculateChannelCost(in CostCalcInput, rules []CostRuleSpec) CostCalcResult {
	if len(rules) == 0 || in.Amount.IsNegative() {
		return CostCalcResult{}
	}
	at := in.At.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}
	scene := in.FeeScene
	if scene <= 0 {
		scene = FeeSceneSuccessTx
	}
	chCode := strings.ToUpper(strings.TrimSpace(in.ChannelCode))

	var (
		best      *CostRuleSpec
		bestScope int
		bestAttr  int
	)

	for i := range rules {
		r := &rules[i]
		if r.BizType != in.BizType || r.FeeScene != scene {
			continue
		}
		if r.ChannelCode != "" && chCode != "" && !strings.EqualFold(r.ChannelCode, chCode) {
			continue
		}
		if !r.EffectiveAt.IsZero() && at.Before(r.EffectiveAt.UTC()) {
			continue
		}
		if r.ExpiredAt != nil && !at.Before(r.ExpiredAt.UTC()) {
			continue
		}

		// 归属作用域匹配与特异性打分：产品级(3) > MID账号级(2) > 通道级(1)
		scopeScore := 1
		if r.ChannelProductID > 0 {
			if in.ChannelProductID != r.ChannelProductID {
				continue
			}
			scopeScore = 3
		} else if r.ChannelAccountID > 0 {
			if in.ChannelAccountID != r.ChannelAccountID {
				continue
			}
			scopeScore = 2
		}

		// 卡跨境与商务卡维度匹配
		attrScore := 0
		if r.CardScope > 0 {
			if in.CardScope != r.CardScope {
				continue
			}
			attrScore++
		}
		if r.IsCommercial >= 0 {
			if in.IsCommercial != r.IsCommercial {
				continue
			}
			attrScore++
		}

		// 阶梯区间匹配（按单笔/日累计/月累计）
		var tierMetric decimal.Decimal
		switch r.TierType {
		case TierTypeSingleAmt:
			tierMetric = in.Amount
		case TierTypeDailyVolume:
			tierMetric = in.DailyVolume
		case TierTypeMonthVolume:
			tierMetric = in.MonthlyVolume
		default:
			tierMetric = decimal.Zero
		}
		if r.TierType > TierTypeNone {
			if r.TierMinAmount.IsPositive() && tierMetric.LessThan(r.TierMinAmount) {
				continue
			}
			if r.TierMaxAmount.IsPositive() && tierMetric.GreaterThan(r.TierMaxAmount) {
				continue
			}
			attrScore++
		}

		if best == nil ||
			scopeScore > bestScope ||
			(scopeScore == bestScope && attrScore > bestAttr) ||
			(scopeScore == bestScope && attrScore == bestAttr && r.Priority < best.Priority) ||
			(scopeScore == bestScope && attrScore == bestAttr && r.Priority == best.Priority && r.RuleID < best.RuleID) {
			best = r
			bestScope = scopeScore
			bestAttr = attrScore
		}
	}

	if best == nil {
		return CostCalcResult{}
	}

	var rawFee decimal.Decimal
	switch best.CalcMode {
	case CalcModeRateOnly:
		rawFee = in.Amount.Mul(best.Rate)
	case CalcModeFixedOnly:
		rawFee = best.FixedFee
	case CalcModeMixed:
		rawFee = in.Amount.Mul(best.Rate).Add(best.FixedFee)
	default:
		rawFee = in.Amount.Mul(best.Rate).Add(best.FixedFee)
	}

	finalFee := rawFee
	if best.MinFee.IsPositive() && finalFee.LessThan(best.MinFee) {
		finalFee = best.MinFee
	}
	if best.MaxFee.IsPositive() && finalFee.GreaterThan(best.MaxFee) {
		finalFee = best.MaxFee
	}
	finalFee = money.RoundAmount(finalFee)

	feeCcy := strings.ToUpper(strings.TrimSpace(best.FeeCurrency))
	if feeCcy == "" {
		feeCcy = strings.ToUpper(strings.TrimSpace(in.Currency))
	}

	return CostCalcResult{
		Matched:     true,
		RuleID:      best.RuleID,
		RuleCode:    best.RuleCode,
		FeeScene:    best.FeeScene,
		CalcMode:    best.CalcMode,
		Rate:        best.Rate,
		FixedFee:    best.FixedFee,
		RawFee:      money.RoundAmount(rawFee),
		FeeAmount:   finalFee,
		FeeCurrency: feeCcy,
		IsRebate:    best.FeeScene == FeeSceneRebate,
	}
}
