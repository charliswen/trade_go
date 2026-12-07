package domain

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/pkg/crypto"
)

const (
	// TargetGlobal 收费规则生效维度：全局默认。
	TargetGlobal int32 = 1
	// TargetBusinessType 收费规则生效维度：商户行业类型（如 GAME/LOAN）。
	TargetBusinessType int32 = 2
	// TargetGroup 收费规则生效维度：商户分组 ID。
	TargetGroup int32 = 3
	// TargetMerchant 收费规则生效维度：指定商户 ID。
	TargetMerchant int32 = 4
	// TargetApp 收费规则生效维度：指定应用/站点 ID。
	TargetApp int32 = 5

	// FeeScenePayoutSuccess 代付费用场景：代付成功手续费。
	FeeScenePayoutSuccess int32 = 1
	// FeeScenePayoutFail 代付费用场景：代付失败手续费。
	FeeScenePayoutFail int32 = 2
	// FeeScenePartialRefund 代付费用场景：部分成功退回处理费。
	FeeScenePartialRefund int32 = 3

	// CalcModeRate 计费方式：纯比例。
	CalcModeRate int32 = 1
	// CalcModeFixed 计费方式：单笔固定。
	CalcModeFixed int32 = 2
	// CalcModeRatePlusFixed 计费方式：比例 + 固定。
	CalcModeRatePlusFixed int32 = 3

	// TierNone 阶梯维度：不限阶梯。
	TierNone int32 = 0
	// TierSingleAmount 阶梯维度：按单笔金额。
	TierSingleAmount int32 = 1
	// TierDailyVolume 阶梯维度：按日累计量。
	TierDailyVolume int32 = 2
	// TierMonthlyVolume 阶梯维度：按月累计量。
	TierMonthlyVolume int32 = 3

	// DeductModeExternal 代付扣款方式：外扣（扣余额 [金额+费]，收款人足额到账）。
	DeductModeExternal int32 = 1
	// DeductModeInternal 代付扣款方式：内扣（扣余额 [金额]，收款人实收 [金额-费]）。
	DeductModeInternal int32 = 2
)

var (
	methodCodePattern  = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,31}$`)
	countryCodePattern = regexp.MustCompile(`^[A-Z]{2}$`)
	currencyPattern    = regexp.MustCompile(`^[A-Z0-9]{3,16}$`)
	feeRuleCodePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{2,63}$`)
)

// ParseNonNegativeDecimal 将十进制金额、比例或阈值字符串解析为非负 decimal.Decimal；空串返回零值，禁止负数或非法格式。
func ParseNonNegativeDecimal(raw, fieldName string) (decimal.Decimal, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return decimal.Zero, nil
	}
	d, err := decimal.NewFromString(trimmed)
	if err != nil {
		return decimal.Zero, fmt.Errorf("invalid %s %q: %w", fieldName, trimmed, err)
	}
	if d.IsNegative() {
		return decimal.Zero, fmt.Errorf("%s cannot be negative", fieldName)
	}
	return d, nil
}

// NormalizeMethodCode 校验并归一化代付方式编码（去空白转大写，2~32 位大写字母/数字/下划线/短横线）。
func NormalizeMethodCode(raw string, required bool) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if code == "" {
		if required {
			return "", errors.New("method_code is required")
		}
		return "", nil
	}
	if !methodCodePattern.MatchString(code) {
		return "", fmt.Errorf("invalid method_code %q", raw)
	}
	return code, nil
}

// NormalizeCountryCode 校验并归一化国家码（允许为空串，非空必须为 2 位 ISO 大写字母）。
func NormalizeCountryCode(raw string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if code == "" {
		return "", nil
	}
	if !countryCodePattern.MatchString(code) {
		return "", fmt.Errorf("country_code must be 2 uppercase letters, got %q", raw)
	}
	return code, nil
}

// NormalizeCurrency 校验并归一化代付或收费币种（去空白转大写，3~16 位大写字母或数字）。
func NormalizeCurrency(raw string, required bool) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if code == "" {
		if required {
			return "", errors.New("currency is required")
		}
		return "", nil
	}
	if !currencyPattern.MatchString(code) {
		return "", fmt.Errorf("invalid currency %q", raw)
	}
	return code, nil
}

// ValidateAmountLimits 校验代付单笔最小、最大及日代付上限的区间一致性（全量十进制比较）。
func ValidateAmountLimits(minAmt, maxAmt, dailyLimit decimal.Decimal) error {
	if minAmt.IsNegative() || maxAmt.IsNegative() || dailyLimit.IsNegative() {
		return errors.New("amount limits cannot be negative")
	}
	if maxAmt.IsPositive() && minAmt.GreaterThan(maxAmt) {
		return errors.New("min_amount cannot exceed max_amount")
	}
	if dailyLimit.IsPositive() && maxAmt.IsPositive() && dailyLimit.LessThan(maxAmt) {
		return errors.New("daily_limit cannot be less than max_amount")
	}
	return nil
}

// NormalizeFeeRuleTarget 校验并归一化代付收费规则生效维度与目标值：
// 1(全局默认)必须为空；2(行业类型)须非空大写；3/4/5(分组/商户/应用)须为正整数字符串。
func NormalizeFeeRuleTarget(targetType int32, targetValue string) (int32, string, error) {
	val := strings.TrimSpace(targetValue)
	switch targetType {
	case TargetGlobal:
		if val != "" {
			return 0, "", errors.New("target_value must be empty for global default rule")
		}
		return TargetGlobal, "", nil
	case TargetBusinessType:
		if val == "" || len(val) > 64 {
			return 0, "", errors.New("target_value (business_type) must be 1-64 chars")
		}
		return TargetBusinessType, strings.ToUpper(val), nil
	case TargetGroup, TargetMerchant, TargetApp:
		id, err := strconv.ParseUint(val, 10, 64)
		if err != nil || id == 0 {
			return 0, "", fmt.Errorf("target_value must be a positive integer id for target_type %d", targetType)
		}
		return targetType, strconv.FormatUint(id, 10), nil
	default:
		return 0, "", fmt.Errorf("invalid target_type %d: must be 1..5", targetType)
	}
}

// ValidatePayoutFeeScene 校验代付费用场景枚举（1:代付成功; 2:代付失败; 3:部分成功退回处理费）。
func ValidatePayoutFeeScene(scene int32) error {
	if scene < FeeScenePayoutSuccess || scene > FeeScenePartialRefund {
		return fmt.Errorf("invalid payout fee_scene %d: must be 1..3", scene)
	}
	return nil
}

// ValidatePayoutFeeValues 校验代付计费方式（1..3）、比例区间 [0, 1] 与封底/封顶区间约束。
func ValidatePayoutFeeValues(calcMode int32, rate, fixedFee, minFee, maxFee decimal.Decimal) error {
	if calcMode < CalcModeRate || calcMode > CalcModeRatePlusFixed {
		return fmt.Errorf("invalid payout calc_mode %d: must be 1..3", calcMode)
	}
	if rate.IsNegative() || rate.GreaterThan(decimal.NewFromInt(1)) {
		return errors.New("rate must be between 0 and 1")
	}
	if fixedFee.IsNegative() || minFee.IsNegative() || maxFee.IsNegative() {
		return errors.New("fee values cannot be negative")
	}
	if maxFee.IsPositive() && minFee.GreaterThan(maxFee) {
		return errors.New("min_fee cannot exceed max_fee")
	}
	return nil
}

// ValidateTierRange 校验代付收费规则阶梯维度与金额区间；当 tierType=0（不限）时自动归一化上下限为 0。
func ValidateTierRange(tierType int32, tierMin, tierMax decimal.Decimal) (decimal.Decimal, decimal.Decimal, error) {
	if tierType < TierNone || tierType > TierMonthlyVolume {
		return decimal.Zero, decimal.Zero, fmt.Errorf("invalid tier_type %d: must be 0..3", tierType)
	}
	if tierType == TierNone {
		return decimal.Zero, decimal.Zero, nil
	}
	if tierMin.IsNegative() || tierMax.IsNegative() {
		return decimal.Zero, decimal.Zero, errors.New("tier amounts cannot be negative")
	}
	if tierMax.IsPositive() && tierMin.GreaterThan(tierMax) {
		return decimal.Zero, decimal.Zero, errors.New("tier_min_amount cannot exceed tier_max_amount")
	}
	return tierMin, tierMax, nil
}

// ValidateEffectiveWindow 校验规则生效时间窗，失效时间（若配置）必须严格晚于生效时间。
func ValidateEffectiveWindow(effectiveAt time.Time, expiredAt sql.NullTime) error {
	if expiredAt.Valid && !expiredAt.Time.After(effectiveAt) {
		return errors.New("expired_at must be after effective_at")
	}
	return nil
}

// ValidateRuleCode 校验手动指定的代付收费规则编码格式。
func ValidateRuleCode(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if !feeRuleCodePattern.MatchString(trimmed) {
		return "", errors.New("rule_code must be 3-64 chars starting with alphanumeric and containing only [A-Za-z0-9_-]")
	}
	return trimmed, nil
}

// GenerateFeeRuleCode 生成代付收费规则唯一编码（"POFR" + 12 位大写随机 Hex）。
func GenerateFeeRuleCode() (string, error) {
	suffix, err := crypto.RandomHex(6)
	if err != nil {
		return "", fmt.Errorf("domain: generate payout fee rule_code: %w", err)
	}
	return "POFR" + strings.ToUpper(suffix), nil
}

// ValidatePayoutPolicy 校验代付风控与二次确认策略关键安全参数：
// 1. deduct_mode 默认外扣(1)，仅允许 1(外扣)/2(内扣)；
// 2. balance_ratio_limit 空串默认 1，必须满足 0 < ratio <= 1；
// 3. confirm_amount_threshold 必须 >= 0；
// 4. 二次确认一次催办 < 二次催办 < 超时自动取消时间。
func ValidatePayoutPolicy(deductMode int32, balanceRatioRaw, confirmThresholdRaw string, remind1, remind2, timeout uint32) (int32, decimal.Decimal, decimal.Decimal, error) {
	normDeduct := deductMode
	if normDeduct == 0 {
		normDeduct = DeductModeExternal
	}
	if normDeduct != DeductModeExternal && normDeduct != DeductModeInternal {
		return 0, decimal.Zero, decimal.Zero, fmt.Errorf("invalid deduct_mode %d: must be 1 (external) or 2 (internal)", deductMode)
	}

	ratio := decimal.NewFromInt(1)
	if strings.TrimSpace(balanceRatioRaw) != "" {
		parsed, err := ParseNonNegativeDecimal(balanceRatioRaw, "balance_ratio_limit")
		if err != nil {
			return 0, decimal.Zero, decimal.Zero, err
		}
		ratio = parsed
	}
	if !ratio.IsPositive() || ratio.GreaterThan(decimal.NewFromInt(1)) {
		return 0, decimal.Zero, decimal.Zero, errors.New("balance_ratio_limit must be > 0 and <= 1")
	}

	threshold, err := ParseNonNegativeDecimal(confirmThresholdRaw, "confirm_amount_threshold")
	if err != nil {
		return 0, decimal.Zero, decimal.Zero, err
	}

	if remind1 > 0 && remind2 > 0 && remind2 <= remind1 {
		return 0, decimal.Zero, decimal.Zero, errors.New("confirm_remind_2_min must be greater than confirm_remind_1_min")
	}
	if timeout > 0 && ((remind1 > 0 && timeout <= remind1) || (remind2 > 0 && timeout <= remind2)) {
		return 0, decimal.Zero, decimal.Zero, errors.New("confirm_timeout_min must be greater than reminder minutes")
	}
	return normDeduct, ratio, threshold, nil
}
