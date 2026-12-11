package logic

import (
	"strings"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/model"
	"trade_go/app/channel/router"
)

// lookupAdapterMetadata 安全读取已注册适配器的能力元数据；注册表为空或适配器未注册时返回 nil。
func lookupAdapterMetadata(reg *adapter.Registry, adapterCode string) *adapter.ChannelMetadata {
	if reg == nil {
		return nil
	}
	adp, ok := reg.Get(strings.TrimSpace(adapterCode))
	if !ok || adp == nil {
		return nil
	}
	meta := adp.Metadata()
	return &meta
}

// buildProductScopeConstraints 汇总通道主表配置与适配器（含具体支付方式）元数据，
// 构建用于「通道 ∩ 适配器 ∩ 支付方式」三方交集校验的约束快照。
func buildProductScopeConstraints(ch *model.TChannel, meta *adapter.ChannelMetadata, bizType int64, methodCode string) router.ProductScopeConstraints {
	normMethod := strings.ToUpper(strings.TrimSpace(methodCode))
	constraints := router.ProductScopeConstraints{
		BizType:    bizType,
		MethodCode: normMethod,
	}
	if ch != nil {
		constraints.ChannelCode = ch.ChannelCode
		constraints.AdapterCode = ch.AdapterCode
		constraints.ChannelCountries = ch.SupportedCountries
		constraints.ChannelCurrencies = ch.SupportedCurrencies
	}
	if meta != nil {
		if constraints.AdapterCode == "" {
			constraints.AdapterCode = meta.Code
		}
		constraints.AdapterCountries = meta.SupportedCountries
		constraints.AdapterCurrencies = meta.SupportedCurrencies
		for _, w := range meta.TradeWays {
			if int64(w.BizType) == bizType && strings.EqualFold(strings.TrimSpace(w.MethodCode), normMethod) {
				constraints.TradeWayCountries = w.SupportedCountries
				constraints.TradeWayCurrencies = w.SupportedCurrencies
				break
			}
		}
	}
	return constraints
}
