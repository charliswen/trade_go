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

	// FeeScenePayinSuccess 代收费用场景：代收成功手续费。
	FeeScenePayinSuccess int32 = 1
	// FeeScenePayinFail 代收费用场景：代收失败手续费。
	FeeScenePayinFail int32 = 2
	// FeeSceneRefund 代收费用场景：退款处理费。
	FeeSceneRefund int32 = 3
	// FeeScenePreDispute 代收费用场景：预拒付处理费。
	FeeScenePreDispute int32 = 4
	// FeeSceneDispute 代收费用场景：正式拒付处理费。
	FeeSceneDispute int32 = 5
	// FeeScene3DS 代收费用场景：3DS 验证费。
	FeeScene3DS int32 = 6

	// CalcModeRate 计费方式：纯比例。
	CalcModeRate int32 = 1
	// CalcModeFixed 计费方式：单笔固定。
	CalcModeFixed int32 = 2
	// CalcModeRatePlusFixed 计费方式：比例 + 固定。
	CalcModeRatePlusFixed int32 = 3
	// CalcModePassThrough 计费方式：按上游实际费用透传。
	CalcModePassThrough int32 = 4
)

var (
	methodCodePattern  = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,31}$`)
	countryCodePattern = regexp.MustCompile(`^[A-Z]{2}$`)
	currencyPattern    = regexp.MustCompile(`^[A-Z0-9]{3,16}$`)
	feeRuleCodePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{2,63}$`)
)

// ParseNonNegativeDecimal 将十进制金额或费率字符串解析为非负 decimal.Decimal；空串返回零值，禁止负数或非法格式。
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

// NormalizeMethodCode 校验并归一化支付方式编码（去空白转大写，需满足 2~32 位大写字母/数字/下划线/短横线）。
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

// NormalizeCurrency 校验并归一化交易或收费币种（去空白转大写，3~16 位大写字母或数字）。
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

// ValidateAmountLimits 校验单笔最小限额、单笔最大限额与日累计限额的区间一致性（全量十进制比较）。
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

// NormalizeFeeRuleTarget 校验并归一化收费规则生效维度与目标值：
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

// ValidatePayinFeeScene 校验代收费用场景枚举（1~6，涵盖交易、退款、预拒付、正式拒付及 3DS）。
func ValidatePayinFeeScene(scene int32) error {
	if scene < FeeScenePayinSuccess || scene > FeeScene3DS {
		return fmt.Errorf("invalid payin fee_scene %d: must be 1..6", scene)
	}
	return nil
}

// ValidatePayinFeeValues 校验代收收费方式与费率/固定费/封底/封顶区间约束：
// 比例费率必须在 [0, 1]（如 0.035 表示 3.5%），封顶非零时不低于封底。
func ValidatePayinFeeValues(calcMode int32, rate, fixedFee, minFee, maxFee decimal.Decimal) error {
	if calcMode < CalcModeRate || calcMode > CalcModePassThrough {
		return fmt.Errorf("invalid payin calc_mode %d: must be 1..4", calcMode)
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

// ValidateEffectiveWindow 校验规则生效时间窗，失效时间（若配置）必须严格晚于生效时间。
func ValidateEffectiveWindow(effectiveAt time.Time, expiredAt sql.NullTime) error {
	if expiredAt.Valid && !expiredAt.Time.After(effectiveAt) {
		return errors.New("expired_at must be after effective_at")
	}
	return nil
}

// ValidateRuleCode 校验手动指定的收费规则编码格式。
func ValidateRuleCode(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if !feeRuleCodePattern.MatchString(trimmed) {
		return "", errors.New("rule_code must be 3-64 chars starting with alphanumeric and containing only [A-Za-z0-9_-]")
	}
	return trimmed, nil
}

// GenerateFeeRuleCode 生成代收收费规则唯一编码（"PIFR" + 12 位大写随机 Hex）。
func GenerateFeeRuleCode() (string, error) {
	suffix, err := crypto.RandomHex(6)
	if err != nil {
		return "", fmt.Errorf("domain: generate payin fee rule_code: %w", err)
	}
	return "PIFR" + strings.ToUpper(suffix), nil
}
