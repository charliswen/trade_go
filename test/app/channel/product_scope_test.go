package channel_test

import (
	"testing"

	"trade_go/app/channel/router"
)

// TestValidateProductScopeThreeWayIntersection 验证「通道配置 ∩ 适配器总范围 ∩ 支付方式支持范围」三方交集校验不变量：
//   - 三层各自声明的国家与币种取严格交集，任意一层不支持即拒绝；
//   - 通配符 "*" 或空切片视为该层不限，按其余受限层交集收口；
//   - countryCode 为空（产品不限国家或未传国家）时跳过国家校验，但仍严格校验币种；
//   - 两层无交集时拒绝所有具体国家。
func TestValidateProductScopeThreeWayIntersection(t *testing.T) {
	// 1. 典型三方交集：适配器 [US,GB,DE,FR,CA,IT,EU,AU] ∩ 通道 [FR,CA,IT,EU,AU] ∩ 方式 [IT,EU,AU] => 仅 IT/EU/AU
	threeWay := router.ProductScopeConstraints{
		ChannelCode:        "PAYPLUS_EU",
		AdapterCode:        "payplus",
		BizType:            1,
		MethodCode:         "CREDIT_CARD",
		ChannelCountries:   "FR,CA,IT,EU,AU",
		ChannelCurrencies:  "USD,GBP,EUR",
		AdapterCountries:   []string{"US", "GB", "DE", "FR", "CA", "IT", "EU", "AU"},
		AdapterCurrencies:  []string{"USD", "GBP", "EUR", "CAD", "AUD"},
		TradeWayCountries:  []string{"IT", "EU", "AU"},
		TradeWayCurrencies: []string{"USD", "EUR", "AUD"},
	}
	for _, okCountry := range []string{"IT", "EU", "AU"} {
		if err := router.ValidateProductScope(threeWay, okCountry, "EUR"); err != nil {
			t.Fatalf("expected country %s + EUR to pass 3-way intersection, got err=%v", okCountry, err)
		}
	}
	for _, badCountry := range []string{"US", "GB", "DE", "FR", "CA", "BR"} {
		if err := router.ValidateProductScope(threeWay, badCountry, "EUR"); err == nil {
			t.Fatalf("expected country %s to be rejected by 3-way intersection", badCountry)
		}
	}

	// 2. 币种三方交集：通道虽配 USD,EUR,GBP，方式仅支持 USD 时必须拦截 EUR 与 GBP；CAD 不在通道也不在方式中
	cashAppScope := router.ProductScopeConstraints{
		ChannelCode:        "PAYPLUS_MAIN",
		AdapterCode:        "payplus",
		BizType:            1,
		MethodCode:         "CASH_APP",
		ChannelCountries:   "US,DE,FR",
		ChannelCurrencies:  "USD,EUR,GBP",
		AdapterCountries:   []string{"US", "GB", "DE", "FR"},
		AdapterCurrencies:  []string{"USD", "EUR", "GBP", "CAD"},
		TradeWayCountries:  []string{"US"},
		TradeWayCurrencies: []string{"USD"},
	}
	if err := router.ValidateProductScope(cashAppScope, "US", "USD"); err != nil {
		t.Fatalf("expected US+USD to pass CASH_APP intersection, got err=%v", err)
	}
	if err := router.ValidateProductScope(cashAppScope, "US", "EUR"); err == nil {
		t.Fatalf("expected US+EUR to be rejected when CASH_APP only supports USD")
	}
	if err := router.ValidateProductScope(cashAppScope, "DE", "USD"); err == nil {
		t.Fatalf("expected DE+USD to be rejected when CASH_APP only supports US")
	}

	// 3. 通配符 "*"（如 sandbox 适配器 * + 通道勾选 BR,US / BRL,USD）正确收口
	sandboxScoped := router.ProductScopeConstraints{
		ChannelCode:        "SANDBOX_LATAM",
		AdapterCode:        "sandbox",
		BizType:            1,
		MethodCode:         "PIX",
		ChannelCountries:   "BR,US",
		ChannelCurrencies:  "BRL,USD",
		AdapterCountries:   []string{"*"},
		AdapterCurrencies:  []string{"*"},
		TradeWayCountries:  []string{"*"},
		TradeWayCurrencies: []string{"*"},
	}
	if err := router.ValidateProductScope(sandboxScoped, "BR", "BRL"); err != nil {
		t.Fatalf("expected BR+BRL to pass sandbox scoped channel, got err=%v", err)
	}
	if err := router.ValidateProductScope(sandboxScoped, "DE", "BRL"); err == nil {
		t.Fatalf("expected DE to be rejected by channel country whitelist")
	}

	// 4. countryCode 为空（不限国家）在币种合法时放行，在币种非法时拦截
	if err := router.ValidateProductScope(cashAppScope, "", "USD"); err != nil {
		t.Fatalf("expected empty country + USD to pass, got err=%v", err)
	}
	if err := router.ValidateProductScope(cashAppScope, "", "GBP"); err == nil {
		t.Fatalf("expected empty country + GBP to be rejected for CASH_APP")
	}

	// 5. 空交集冲突场景（通道仅配 DE,FR 而支付方式仅支持 US）：任意具体国家都必须被拒绝
	conflictScope := router.ProductScopeConstraints{
		ChannelCode:        "PAYPLUS_EU_ONLY",
		AdapterCode:        "payplus",
		BizType:            1,
		MethodCode:         "CASH_APP",
		ChannelCountries:   "DE,FR",
		ChannelCurrencies:  "USD",
		AdapterCountries:   []string{"US", "DE", "FR"},
		AdapterCurrencies:  []string{"USD"},
		TradeWayCountries:  []string{"US"},
		TradeWayCurrencies: []string{"USD"},
	}
	for _, c := range []string{"US", "DE", "FR"} {
		if err := router.ValidateProductScope(conflictScope, c, "USD"); err == nil {
			t.Fatalf("expected empty country intersection to reject %s", c)
		}
	}
}
