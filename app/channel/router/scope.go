package router

import (
	"fmt"
	"strings"

	"trade_go/pkg/conv"
)

// ProductScopeConstraints 描述单个通道产品生效所需满足的三层能力交集约束：
// 通道配置（t_channel）∩ 适配器总能力（AdapterMetadata）∩ 具体支付方式（TradeWaySpec）。
type ProductScopeConstraints struct {
	ChannelCode        string   // 通道编码（用于错误提示上下文）
	AdapterCode        string   // 适配器编码（用于错误提示上下文）
	BizType            int64    // 业务类型：1=代收, 2=代付
	MethodCode         string   // 支付方式编码（如 CREDIT_CARD / CASH_APP）
	ChannelCountries   string   // 通道级国家 CSV（"*" 或空表示不限）
	ChannelCurrencies  string   // 通道级币种 CSV（"*" 或空表示不限）
	AdapterCountries   []string // 适配器总支持国家列表（含 "*" 或空切片表示不限）
	AdapterCurrencies  []string // 适配器总支持币种列表（含 "*" 或空切片表示不限）
	TradeWayCountries  []string // 当前支付方式支持国家列表（含 "*" 或空切片表示不限）
	TradeWayCurrencies []string // 当前支付方式支持币种列表（含 "*" 或空切片表示不限）
}

// MatchesScopeSlice 判断字符串切片范围配置（国家或币种）是否支持目标编码；
// 空切片、全空串或包含 "*" 时视为不限放行，否则大小写不敏感精确整词匹配。
func MatchesScopeSlice(scope []string, target string) bool {
	t := strings.ToUpper(strings.TrimSpace(target))
	if t == "" {
		return true
	}
	hasConstraint := false
	matched := false
	for _, item := range scope {
		up := strings.ToUpper(strings.TrimSpace(item))
		if up == "" {
			continue
		}
		if up == "*" {
			return true
		}
		hasConstraint = true
		if up == t {
			matched = true
		}
	}
	if !hasConstraint {
		return true
	}
	return matched
}

// ValidateProductScope 校验目标国家与币种是否同时落在「通道 ∩ 适配器 ∩ 支付方式」三方交集内。
// 当 countryCode 为空串（代表产品不限国家或请求未带国家）时跳过国家校验，仍强制校验币种。
func ValidateProductScope(c ProductScopeConstraints, countryCode, currency string) error {
	country := strings.ToUpper(strings.TrimSpace(countryCode))
	ccy := strings.ToUpper(strings.TrimSpace(currency))
	method := strings.ToUpper(strings.TrimSpace(c.MethodCode))

	if country != "" {
		if !MatchesScopeCSV(c.ChannelCountries, country) {
			return fmt.Errorf("channel %q does not support country %q (configured: %q)", c.ChannelCode, country, c.ChannelCountries)
		}
		if !MatchesScopeSlice(c.AdapterCountries, country) {
			return fmt.Errorf("adapter %q does not support country %q (supported: %s)", c.AdapterCode, country, formatScopeSlice(c.AdapterCountries))
		}
		if !MatchesScopeSlice(c.TradeWayCountries, country) {
			return fmt.Errorf("trade way %s (biz_type=%d) of adapter %q does not support country %q (supported: %s)", method, c.BizType, c.AdapterCode, country, formatScopeSlice(c.TradeWayCountries))
		}
	}

	if ccy != "" {
		if !MatchesScopeCSV(c.ChannelCurrencies, ccy) {
			return fmt.Errorf("channel %q does not support currency %q (configured: %q)", c.ChannelCode, ccy, c.ChannelCurrencies)
		}
		if !MatchesScopeSlice(c.AdapterCurrencies, ccy) {
			return fmt.Errorf("adapter %q does not support currency %q (supported: %s)", c.AdapterCode, ccy, formatScopeSlice(c.AdapterCurrencies))
		}
		if !MatchesScopeSlice(c.TradeWayCurrencies, ccy) {
			return fmt.Errorf("trade way %s (biz_type=%d) of adapter %q does not support currency %q (supported: %s)", method, c.BizType, c.AdapterCode, ccy, formatScopeSlice(c.TradeWayCurrencies))
		}
	}

	return nil
}

func formatScopeSlice(scope []string) string {
	clean := make([]string, 0, len(scope))
	for _, item := range scope {
		if up := strings.ToUpper(strings.TrimSpace(item)); up != "" {
			clean = append(clean, up)
		}
	}
	if len(clean) == 0 {
		return "*"
	}
	return conv.SliceToCSV(clean)
}
