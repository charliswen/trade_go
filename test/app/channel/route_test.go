package channel_test

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/channel/router"
)

// TestNormalizeCountryAndCurrencyLists 验证国家码/币种码归一化（大写去重、通配符 * 折叠与非法码拦截）。
func TestNormalizeCountryAndCurrencyLists(t *testing.T) {
	csv, list, err := router.NormalizeCountryList([]string{"us", "br, US", "mx"})
	if err != nil {
		t.Fatalf("NormalizeCountryList failed: %v", err)
	}
	if csv != "US,BR,MX" || len(list) != 3 {
		t.Fatalf("unexpected country normalization: csv=%q list=%v", csv, list)
	}

	csvWild, listWild, err := router.NormalizeCountryList([]string{"US", "*"})
	if err != nil || csvWild != "*" || len(listWild) != 1 || listWild[0] != "*" {
		t.Fatalf("expected wildcard collapse to '*', got csv=%q list=%v err=%v", csvWild, listWild, err)
	}

	if _, _, err := router.NormalizeCountryList([]string{"USA"}); err == nil {
		t.Fatalf("expected error for 3-letter country code USA")
	}

	ccyCSV, ccyList, err := router.NormalizeCurrencyList([]string{"usd", "brl, USD", "eur"})
	if err != nil {
		t.Fatalf("NormalizeCurrencyList failed: %v", err)
	}
	if ccyCSV != "USD,BRL,EUR" || len(ccyList) != 3 {
		t.Fatalf("unexpected currency normalization: csv=%q list=%v", ccyCSV, ccyList)
	}

	if _, _, err := router.NormalizeCurrencyList([]string{"US"}); err == nil {
		t.Fatalf("expected error for 2-letter currency code US")
	}
}

// TestMatchesScopeCSV 验证逗号分隔国家/币种范围匹配（空串/* 放行、整词精确匹配避免 US 误伤 AUS）。
func TestMatchesScopeCSV(t *testing.T) {
	cases := []struct {
		scope  string
		target string
		want   bool
	}{
		{"", "BR", true},
		{"*", "JP", true},
		{"US,BR,MX", "br", true},
		{"US,BR,MX", "JP", false},
		{"AUS,CAN", "US", false},
		{"USD,BRL", "", true},
	}
	for _, tc := range cases {
		if got := router.MatchesScopeCSV(tc.scope, tc.target); got != tc.want {
			t.Errorf("MatchesScopeCSV(%q, %q) = %v, want %v", tc.scope, tc.target, got, tc.want)
		}
	}
}

// TestEvaluateRouteScopeBoundsAndExclude 验证通道支持的国家/币种范围、单笔限额、固定面额、状态与排除列表筛选。
func TestEvaluateRouteScopeBoundsAndExclude(t *testing.T) {
	pool := []router.ProductCandidate{
		{
			ProductID:              1,
			AccountID:              11,
			ChannelCode:            "CH_LATAM",
			AccountCode:            "LATAM_MID1",
			AdapterCode:            "sandbox_psp",
			SupportedCountriesCSV:  "BR,MX",
			SupportedCurrenciesCSV: "BRL,MXN",
			MethodCode:             "PIX",
			CountryCode:            "BR",
			Currency:               "BRL",
			MinAmount:              decimal.RequireFromString("10"),
			MaxAmount:              decimal.RequireFromString("5000"),
			DefaultWeight:          100,
			ChannelEnabled:         true,
			AccountEnabled:         true,
			ProductEnabled:         true,
		},
		{
			ProductID:              2,
			AccountID:              12,
			ChannelCode:            "CH_GLOBAL",
			AccountCode:            "GLOBAL_MID1",
			AdapterCode:            "sandbox_psp",
			SupportedCountriesCSV:  "*",
			SupportedCurrenciesCSV: "*",
			MethodCode:             "PIX",
			CountryCode:            "",
			Currency:               "BRL",
			MinAmount:              decimal.RequireFromString("50"),
			MaxAmount:              decimal.RequireFromString("1000"),
			FixedAmountsCSV:        "100,200,500",
			DefaultWeight:          200,
			ChannelEnabled:         true,
			AccountEnabled:         true,
			ProductEnabled:         true,
		},
		{
			ProductID:              3,
			AccountID:              13,
			ChannelCode:            "CH_DISABLED",
			AccountCode:            "DIS_MID1",
			AdapterCode:            "sandbox_psp",
			SupportedCountriesCSV:  "*",
			SupportedCurrenciesCSV: "*",
			MethodCode:             "PIX",
			CountryCode:            "BR",
			Currency:               "BRL",
			DefaultWeight:          500,
			ChannelEnabled:         false,
			AccountEnabled:         true,
			ProductEnabled:         true,
		},
	}

	// 金额 100 同时满足两个启用通道，按默认权重降序 GLOBAL_MID1(200) > LATAM_MID1(100)
	res := router.EvaluateRoute(router.RouteInput{
		BizType:     1,
		MethodCode:  "PIX",
		CountryCode: "BR",
		Currency:    "BRL",
		Amount:      decimal.RequireFromString("100"),
	}, pool, nil, nil)
	if len(res) != 2 || res[0].AccountCode != "GLOBAL_MID1" || res[1].AccountCode != "LATAM_MID1" {
		t.Fatalf("unexpected route order: %+v", res)
	}

	// 金额 150 不在 CH_GLOBAL 的固定面额 100,200,500 内，仅剩 CH_LATAM
	resFixed := router.EvaluateRoute(router.RouteInput{
		BizType:     1,
		MethodCode:  "PIX",
		CountryCode: "BR",
		Currency:    "BRL",
		Amount:      decimal.RequireFromString("150"),
	}, pool, nil, nil)
	if len(resFixed) != 1 || resFixed[0].ChannelCode != "CH_LATAM" {
		t.Fatalf("expected only CH_LATAM for non-fixed amount 150, got %+v", resFixed)
	}

	// 级联重试排除 CH_GLOBAL 后仅剩 CH_LATAM
	resEx := router.EvaluateRoute(router.RouteInput{
		BizType:         1,
		MethodCode:      "PIX",
		CountryCode:     "BR",
		Currency:        "BRL",
		Amount:          decimal.RequireFromString("100"),
		ExcludeChannels: []string{"CH_GLOBAL"},
	}, pool, nil, nil)
	if len(resEx) != 1 || resEx[0].ChannelCode != "CH_LATAM" {
		t.Fatalf("expected only CH_LATAM after excluding CH_GLOBAL, got %+v", resEx)
	}

	// 金额 5 低于全部下限，应返回空候选
	resLow := router.EvaluateRoute(router.RouteInput{
		BizType:     1,
		MethodCode:  "PIX",
		CountryCode: "BR",
		Currency:    "BRL",
		Amount:      decimal.RequireFromString("5"),
	}, pool, nil, nil)
	if len(resLow) != 0 {
		t.Fatalf("expected empty candidates for amount 5, got %+v", resLow)
	}
}

// TestEvaluateRouteMerchantPoliciesAndRulePriority 验证商户黑名单/白名单/锁定策略与路由规则特异性优先级。
func TestEvaluateRouteMerchantPoliciesAndRulePriority(t *testing.T) {
	pool := []router.ProductCandidate{
		{
			ProductID: 1, AccountID: 101, ChannelCode: "CH_A", AccountCode: "A_MID1", AdapterCode: "sandbox_psp",
			SupportedCountriesCSV: "US", SupportedCurrenciesCSV: "USD", MethodCode: "CARD", CountryCode: "US", Currency: "USD",
			DefaultWeight: 100, ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true,
		},
		{
			ProductID: 2, AccountID: 102, ChannelCode: "CH_B", AccountCode: "B_MID1", AdapterCode: "sandbox_psp",
			SupportedCountriesCSV: "US", SupportedCurrenciesCSV: "USD", MethodCode: "CARD", CountryCode: "US", Currency: "USD",
			DefaultWeight: 100, ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true,
		},
	}

	rules := []router.RouteRuleSpec{
		{
			RuleCode: "GLOBAL_RULE", TargetType: 1, TargetID: 0, MethodCode: "CARD", CountryCode: "US", Currency: "USD",
			EnableFailover: true, Priority: 1,
			Targets: []router.RouteRuleTargetSpec{
				{ProductID: 1, AccountID: 101, ChannelCode: "CH_A", Weight: 100, Sort: 1},
				{ProductID: 2, AccountID: 102, ChannelCode: "CH_B", Weight: 50, Sort: 2},
			},
		},
		{
			RuleCode: "MERCHANT_42_BIN", TargetType: 3, TargetID: 42, MethodCode: "CARD", CountryCode: "US", Currency: "USD",
			CardBINPrefix: "411111", EnableFailover: false, Priority: 10,
			Targets: []router.RouteRuleTargetSpec{
				{ProductID: 2, AccountID: 102, ChannelCode: "CH_B", Weight: 300, Sort: 1},
			},
		},
	}

	// 1. 商户 42 且卡 BIN 命中 411111 -> 商户专属规则优先于全局规则，CH_B 排第一且关闭自动切通道
	res := router.EvaluateRoute(router.RouteInput{
		BizType: 1, MerchantID: 42, MethodCode: "CARD", CountryCode: "US", Currency: "USD",
		Amount: decimal.RequireFromString("50"), CardBIN: "41111100",
	}, pool, nil, rules)
	if len(res) != 2 || res[0].ChannelCode != "CH_B" || res[0].MatchedRuleCode != "MERCHANT_42_BIN" || res[0].AllowFailover {
		t.Fatalf("expected MERCHANT_42_BIN to prioritize CH_B with AllowFailover=false, got %+v", res)
	}

	// 2. 商户锁定 CH_A (PolicyType=4) -> 仅返回 CH_A 且强制 AllowFailover=false
	locked := router.EvaluateRoute(router.RouteInput{
		BizType: 1, MerchantID: 42, MethodCode: "CARD", CountryCode: "US", Currency: "USD",
		Amount: decimal.RequireFromString("50"),
	}, pool, []router.MerchantPolicy{
		{ChannelCode: "CH_A", PolicyType: 4, AllowFailover: true, WeightOverride: -1},
	}, rules)
	if len(locked) != 1 || locked[0].ChannelCode != "CH_A" || locked[0].AllowFailover {
		t.Fatalf("expected locked CH_A with AllowFailover=false, got %+v", locked)
	}

	// 3. 黑名单屏蔽 CH_A (PolicyType=2) -> 仅返回 CH_B
	blacklisted := router.EvaluateRoute(router.RouteInput{
		BizType: 1, MerchantID: 99, MethodCode: "CARD", CountryCode: "US", Currency: "USD",
		Amount: decimal.RequireFromString("50"),
	}, pool, []router.MerchantPolicy{
		{ChannelCode: "CH_A", PolicyType: 2, WeightOverride: -1},
	}, rules)
	if len(blacklisted) != 1 || blacklisted[0].ChannelCode != "CH_B" {
		t.Fatalf("expected only CH_B after blacklisting CH_A, got %+v", blacklisted)
	}
}

// TestFxRateInverseAndCrossPivot 验证倒数汇率与 USD 锚定交叉汇率高精度计算及非正数拦截。
func TestFxRateInverseAndCrossPivot(t *testing.T) {
	inv, err := router.ComputeInverseRate(decimal.RequireFromString("5.00000000"))
	if err != nil || inv.StringFixed(8) != "0.20000000" {
		t.Fatalf("unexpected inverse rate: %s err=%v", inv.StringFixed(8), err)
	}
	if _, err := router.ComputeInverseRate(decimal.Zero); err == nil {
		t.Fatalf("expected error for zero fx rate")
	}

	// 1 USD = 0.80 EUR, 1 USD = 5.00 BRL => 1 EUR = 6.25 BRL
	cross, err := router.ComputeCrossRateViaPivot(
		decimal.RequireFromString("0.80"),
		decimal.RequireFromString("5.00"),
	)
	if err != nil || cross.StringFixed(8) != "6.25000000" {
		t.Fatalf("unexpected cross rate: %s err=%v", cross.StringFixed(8), err)
	}
}
