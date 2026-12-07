// Package fee 实现代收与争议场景商户手续费的纯内存、零 float64 精确计费引擎：
// 按最精准生效维度（应用 > 商户 > 商户组 > 行业类型 > 全局默认）与优先级匹配 t_payin_fee_rule，
// 支持纯比例、单笔固定、比例+固定三种计算模式以及封底/封顶约束。
package fee

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/pkg/money"
)

// 费用规则生效维度（对应 t_payin_fee_rule.target_type）。
const (
	TargetGlobal       int32 = 1 // 全局默认
	TargetBusinessType int32 = 2 // 商户行业类型（GAME/LOAN 等）
	TargetGroup        int32 = 3 // 商户分组 group_id
	TargetMerchant     int32 = 4 // 指定商户 merchant_id
	TargetApp          int32 = 5 // 指定应用 app_id
)

// 费用场景枚举（对应 t_payin_fee_rule.fee_scene）。
const (
	ScenePayinSuccess int32 = 1 // 代收成功手续费
	ScenePayinFail    int32 = 2 // 代收失败手续费
	SceneRefundFee    int32 = 3 // 退款处理费
	ScenePreDispute   int32 = 4 // 预拒付处理费
	SceneDispute      int32 = 5 // 正式拒付处理费
	SceneThreeDS      int32 = 6 // 3DS 验证费
)

// 计费模式枚举（对应 t_payin_fee_rule.calc_mode）。
const (
	CalcModeRate        int32 = 1 // 纯比例
	CalcModeFixed       int32 = 2 // 单笔固定
	CalcModeRatePlusFix int32 = 3 // 比例 + 固定
	CalcModePassthrough int32 = 4 // 按上游实际费用透传
)

// Rule 表示一条参与计费匹配的商户代收收费规则（脱离数据库模型，便于纯逻辑测试）。
type Rule struct {
	RuleCode    string
	TargetType  int32
	TargetValue string
	FeeScene    int32
	MethodCode  string
	CountryCode string
	Currency    string
	ChannelCode string
	CalcMode    int32
	Rate        decimal.Decimal
	FixedFee    decimal.Decimal
	MinFee      decimal.Decimal
	MaxFee      decimal.Decimal
	FeeCurrency string
	Priority    int64
	EffectiveAt time.Time
	ExpiredAt   *time.Time
	Version     uint64
	Status      int32
}

// CalcInput 描述一次商户手续费试算请求的全部上下文维度。
type CalcInput struct {
	FeeScene          int32
	MerchantID        uint64
	AppID             uint64
	BusinessType      string
	GroupIDs          []uint64
	MethodCode        string
	CountryCode       string
	Currency          string
	ChannelCode       string
	Amount            decimal.Decimal
	UpstreamActualFee decimal.Decimal // 仅 CalcModePassthrough 使用
	Now               time.Time
}

// CalcResult 保存命中的收费规则、精确手续费以及落库不可变规则快照。
type CalcResult struct {
	Matched      bool
	RuleCode     string
	RuleVersion  uint64
	FeeAmount    decimal.Decimal
	FeeCurrency  string
	RuleSnapshot string
}

// Calculate 按维度精准度与优先级匹配生效中的收费规则，并输出零 float64 精确手续费结果。
func Calculate(in CalcInput, rules []Rule) CalcResult {
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	method := strings.ToUpper(strings.TrimSpace(in.MethodCode))
	country := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	channelCode := strings.TrimSpace(in.ChannelCode)
	bizType := strings.ToUpper(strings.TrimSpace(in.BusinessType))

	groupSet := make(map[string]struct{}, len(in.GroupIDs))
	for _, gid := range in.GroupIDs {
		groupSet[strconv.FormatUint(gid, 10)] = struct{}{}
	}
	merchantStr := strconv.FormatUint(in.MerchantID, 10)
	appStr := strconv.FormatUint(in.AppID, 10)

	type candidate struct {
		rule        Rule
		specificity int
	}
	var matched []candidate
	for _, r := range rules {
		if r.Status != 1 || r.FeeScene != in.FeeScene {
			continue
		}
		if !r.EffectiveAt.IsZero() && now.Before(r.EffectiveAt) {
			continue
		}
		if r.ExpiredAt != nil && !r.ExpiredAt.IsZero() && now.After(*r.ExpiredAt) {
			continue
		}
		// 1. 校验主体维度命中
		tv := strings.TrimSpace(r.TargetValue)
		switch r.TargetType {
		case TargetApp:
			if in.AppID == 0 || tv != appStr {
				continue
			}
		case TargetMerchant:
			if in.MerchantID == 0 || tv != merchantStr {
				continue
			}
		case TargetGroup:
			if _, ok := groupSet[tv]; !ok {
				continue
			}
		case TargetBusinessType:
			if bizType == "" || !strings.EqualFold(tv, bizType) {
				continue
			}
		case TargetGlobal:
			// 全局规则不限主体
		default:
			continue
		}

		// 2. 校验交易维度（空值表示通配符不限）并累加精准度权重
		spec := int(r.TargetType) * 100
		if rm := strings.ToUpper(strings.TrimSpace(r.MethodCode)); rm != "" {
			if rm != method {
				continue
			}
			spec += 20
		}
		if rc := strings.ToUpper(strings.TrimSpace(r.CountryCode)); rc != "" {
			if rc != country {
				continue
			}
			spec += 15
		}
		if rcur := strings.ToUpper(strings.TrimSpace(r.Currency)); rcur != "" {
			if rcur != currency {
				continue
			}
			spec += 10
		}
		if rch := strings.TrimSpace(r.ChannelCode); rch != "" {
			if !strings.EqualFold(rch, channelCode) {
				continue
			}
			spec += 25
		}
		matched = append(matched, candidate{rule: r, specificity: spec})
	}

	if len(matched) == 0 {
		return CalcResult{
			Matched:     false,
			FeeAmount:   decimal.Zero,
			FeeCurrency: currency,
		}
	}

	// 排序规则：主体与条件精准度越高越优先 → 同精准度 priority 越小越优先 → rule_code 字典序稳定兜底
	sort.SliceStable(matched, func(i, j int) bool {
		if matched[i].specificity != matched[j].specificity {
			return matched[i].specificity > matched[j].specificity
		}
		if matched[i].rule.Priority != matched[j].rule.Priority {
			return matched[i].rule.Priority < matched[j].rule.Priority
		}
		return matched[i].rule.RuleCode < matched[j].rule.RuleCode
	})

	best := matched[0].rule
	var rawFee decimal.Decimal
	switch best.CalcMode {
	case CalcModeRate:
		rawFee = in.Amount.Mul(best.Rate)
	case CalcModeFixed:
		rawFee = best.FixedFee
	case CalcModeRatePlusFix:
		rawFee = in.Amount.Mul(best.Rate).Add(best.FixedFee)
	case CalcModePassthrough:
		rawFee = in.UpstreamActualFee
	default:
		rawFee = decimal.Zero
	}

	// 封底与封顶约束（0 表示不限）
	if best.MinFee.IsPositive() && rawFee.LessThan(best.MinFee) {
		rawFee = best.MinFee
	}
	if best.MaxFee.IsPositive() && rawFee.GreaterThan(best.MaxFee) {
		rawFee = best.MaxFee
	}
	if rawFee.IsNegative() {
		rawFee = decimal.Zero
	}
	finalFee := money.RoundAmount(rawFee)

	feeCur := strings.ToUpper(strings.TrimSpace(best.FeeCurrency))
	if feeCur == "" {
		feeCur = currency
	}
	snapshot := fmt.Sprintf("code=%s;v=%d;mode=%d;rate=%s;fixed=%s;min=%s;max=%s",
		best.RuleCode, best.Version, best.CalcMode,
		best.Rate.String(), best.FixedFee.String(), best.MinFee.String(), best.MaxFee.String())

	return CalcResult{
		Matched:      true,
		RuleCode:     best.RuleCode,
		RuleVersion:  best.Version,
		FeeAmount:    finalFee,
		FeeCurrency:  feeCur,
		RuleSnapshot: snapshot,
	}
}
