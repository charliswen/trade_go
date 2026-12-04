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
			AdapterCode:            "sandbox",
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
			AdapterCode:            "sandbox",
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
			AdapterCode:            "sandbox",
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
			ProductID: 1, AccountID: 101, ChannelCode: "CH_A", AccountCode: "A_MID1", AdapterCode: "sandbox",
			SupportedCountriesCSV: "US", SupportedCurrenciesCSV: "USD", MethodCode: "CARD", CountryCode: "US", Currency: "USD",
			DefaultWeight: 100, ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true,
		},
		{
			ProductID: 2, AccountID: 102, ChannelCode: "CH_B", AccountCode: "B_MID1", AdapterCode: "sandbox",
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

// TestParseAgentChain 验证代理链解析：从直属代理到顶层代理（由近及远）有序去重。
func TestParseAgentChain(t *testing.T) {
	chain := router.ParseAgentChain(12, ",1,5,12,")
	if len(chain) != 3 || chain[0] != 12 || chain[1] != 5 || chain[2] != 1 {
		t.Fatalf("expected [12 5 1], got %v", chain)
	}
	empty := router.ParseAgentChain(0, "")
	if len(empty) != 0 {
		t.Fatalf("expected empty agent chain, got %v", empty)
	}
}

// TestEvaluateRouteSameChannelMultipleLimitProducts 验证同通道同 MID 同支付方式配置多个不同限额档位产品，
// 并同时将其中多个档位绑定到指定商户时，按交易金额精准命中对应档位且严禁外泄至未绑定档位。
func TestEvaluateRouteSameChannelMultipleLimitProducts(t *testing.T) {
	pool := []router.ProductCandidate{
		{
			ProductID: 101, ProductCode: "SBX_PIX_SMALL", ProductName: "PIX小额(10-500)", ProductPriority: 20,
			AccountID: 1, ChannelCode: "SBX", AccountCode: "SBX_MID1", AdapterCode: "sandbox",
			SupportedCountriesCSV: "BR", SupportedCurrenciesCSV: "BRL", MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
			MinAmount: decimal.RequireFromString("10"), MaxAmount: decimal.RequireFromString("500"),
			DefaultWeight: 100, ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true,
		},
		{
			ProductID: 102, ProductCode: "SBX_PIX_LARGE", ProductName: "PIX大额(500.01-50000)", ProductPriority: 30,
			AccountID: 1, ChannelCode: "SBX", AccountCode: "SBX_MID1", AdapterCode: "sandbox",
			SupportedCountriesCSV: "BR", SupportedCurrenciesCSV: "BRL", MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
			MinAmount: decimal.RequireFromString("500.01"), MaxAmount: decimal.RequireFromString("50000"),
			DefaultWeight: 100, ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true,
		},
		{
			ProductID: 103, ProductCode: "SBX_PIX_VIP", ProductName: "PIX VIP未授权档位", ProductPriority: 10,
			AccountID: 1, ChannelCode: "SBX", AccountCode: "SBX_MID1", AdapterCode: "sandbox",
			SupportedCountriesCSV: "BR", SupportedCurrenciesCSV: "BRL", MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
			MinAmount: decimal.RequireFromString("100"), MaxAmount: decimal.RequireFromString("100000"),
			DefaultWeight: 500, ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true,
		},
	}

	// 将同一通道/MID 下的小额 + 大额两个 PIX 产品同时绑定到商户 1001（不绑定 VIP 档位）
	policies := []router.MerchantPolicy{
		{TargetType: router.PolicyTargetMerchant, TargetID: 1001, ChannelProductID: 101, ChannelCode: "SBX", MethodCode: "PIX", Currency: "BRL", PolicyType: 1, AllowFailover: true, WeightOverride: -1},
		{TargetType: router.PolicyTargetMerchant, TargetID: 1001, ChannelProductID: 102, ChannelCode: "SBX", MethodCode: "PIX", Currency: "BRL", PolicyType: 1, AllowFailover: true, WeightOverride: -1},
	}

	// 1. 金额 200 -> 精准命中 SBX_PIX_SMALL（不外泄到更高优先级的 SBX_PIX_VIP）
	rSmall := router.EvaluateRoute(router.RouteInput{
		BizType: 1, MerchantID: 1001, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: decimal.RequireFromString("200"),
	}, pool, policies, nil)
	if len(rSmall) != 1 || rSmall[0].ProductCode != "SBX_PIX_SMALL" || rSmall[0].PolicyScope != router.PolicyScopeMerchant {
		t.Fatalf("expected SBX_PIX_SMALL under MERCHANT scope, got %+v", rSmall)
	}

	// 2. 金额 2000 -> 精准命中 SBX_PIX_LARGE
	rLarge := router.EvaluateRoute(router.RouteInput{
		BizType: 1, MerchantID: 1001, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: decimal.RequireFromString("2000"),
	}, pool, policies, nil)
	if len(rLarge) != 1 || rLarge[0].ProductCode != "SBX_PIX_LARGE" || rLarge[0].PolicyScope != router.PolicyScopeMerchant {
		t.Fatalf("expected SBX_PIX_LARGE under MERCHANT scope, got %+v", rLarge)
	}

	// 3. 金额 60000 超出商户已绑定的两个档位上限，虽在未授权 SBX_PIX_VIP 范围内也绝不外泄
	rOverflow := router.EvaluateRoute(router.RouteInput{
		BizType: 1, MerchantID: 1001, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: decimal.RequireFromString("60000"),
	}, pool, policies, nil)
	if len(rOverflow) != 0 {
		t.Fatalf("expected strict isolation (0 candidates) for amount 60000, got %+v", rOverflow)
	}
}

// TestEvaluateRouteHierarchicalInheritanceAndOverride 验证分级继承与覆盖优先级：
// 商户自身 > 商户组 > 直属代理 > 上级代理（由近及远） > 全局默认，且按「业务类型 + 支付方式 + 币种」独立继承。
func TestEvaluateRouteHierarchicalInheritanceAndOverride(t *testing.T) {
	pool := []router.ProductCandidate{
		{ProductID: 1, ProductCode: "PIX_A", AccountID: 11, ChannelCode: "CH_A", AccountCode: "A1", AdapterCode: "sandbox", SupportedCountriesCSV: "BR", SupportedCurrenciesCSV: "BRL", MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", DefaultWeight: 100, ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true},
		{ProductID: 2, ProductCode: "PIX_B", AccountID: 12, ChannelCode: "CH_B", AccountCode: "B1", AdapterCode: "sandbox", SupportedCountriesCSV: "BR", SupportedCurrenciesCSV: "BRL", MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", DefaultWeight: 100, ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true},
		{ProductID: 3, ProductCode: "PIX_C", AccountID: 13, ChannelCode: "CH_C", AccountCode: "C1", AdapterCode: "sandbox", SupportedCountriesCSV: "BR", SupportedCurrenciesCSV: "BRL", MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", DefaultWeight: 100, ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true},
		{ProductID: 4, ProductCode: "PIX_D", AccountID: 14, ChannelCode: "CH_D", AccountCode: "D1", AdapterCode: "sandbox", SupportedCountriesCSV: "BR", SupportedCurrenciesCSV: "BRL", MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", DefaultWeight: 100, ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true},
		{ProductID: 5, ProductCode: "CARD_A", AccountID: 15, ChannelCode: "CH_CARD", AccountCode: "CARD1", AdapterCode: "sandbox", SupportedCountriesCSV: "BR", SupportedCurrenciesCSV: "BRL", MethodCode: "CARD", CountryCode: "BR", Currency: "BRL", DefaultWeight: 100, ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true},
	}

	// 顶层代理 10 配置了 PIX->PIX_A 与 CARD->CARD_A
	rootAgentPolicies := []router.MerchantPolicy{
		{TargetType: router.PolicyTargetAgent, TargetID: 10, ChannelProductID: 1, ChannelCode: "CH_A", MethodCode: "PIX", Currency: "BRL", PolicyType: 1, AllowFailover: true, WeightOverride: -1},
		{TargetType: router.PolicyTargetAgent, TargetID: 10, ChannelProductID: 5, ChannelCode: "CH_CARD", MethodCode: "CARD", Currency: "BRL", PolicyType: 1, AllowFailover: true, WeightOverride: -1},
	}

	// 1. 仅顶层代理 10 有配置 -> 直属代理 20 与商户 1001 均无配置 -> 商户自动继承顶层代理 10
	r1 := router.EvaluateRoute(router.RouteInput{
		BizType: 1, MerchantID: 1001, AgentChain: []uint64{20, 10}, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: decimal.RequireFromString("100"),
	}, pool, rootAgentPolicies, nil)
	if len(r1) != 1 || r1[0].ProductCode != "PIX_A" || r1[0].PolicyScope != router.PolicyScopeAgent {
		t.Fatalf("expected merchant to inherit root agent PIX_A, got %+v", r1)
	}

	// 2. 直属二级代理 20 单独配置 PIX->PIX_B -> 下级商户 PIX 优先继承直属代理 20，CARD 仍继承顶层代理 10
	withSubAgent := append(append([]router.MerchantPolicy{}, rootAgentPolicies...), router.MerchantPolicy{
		TargetType: router.PolicyTargetAgent, TargetID: 20, ChannelProductID: 2, ChannelCode: "CH_B", MethodCode: "PIX", Currency: "BRL", PolicyType: 1, AllowFailover: true, WeightOverride: -1,
	})
	r2Pix := router.EvaluateRoute(router.RouteInput{
		BizType: 1, MerchantID: 1001, AgentChain: []uint64{20, 10}, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: decimal.RequireFromString("100"),
	}, pool, withSubAgent, nil)
	if len(r2Pix) != 1 || r2Pix[0].ProductCode != "PIX_B" || r2Pix[0].PolicyScope != router.PolicyScopeAgent {
		t.Fatalf("expected direct sub-agent PIX_B to override root agent, got %+v", r2Pix)
	}
	r2Card := router.EvaluateRoute(router.RouteInput{
		BizType: 1, MerchantID: 1001, AgentChain: []uint64{20, 10}, MethodCode: "CARD", CountryCode: "BR", Currency: "BRL", Amount: decimal.RequireFromString("100"),
	}, pool, withSubAgent, nil)
	if len(r2Card) != 1 || r2Card[0].ProductCode != "CARD_A" || r2Card[0].PolicyScope != router.PolicyScopeAgent {
		t.Fatalf("expected CARD to still inherit root agent CARD_A, got %+v", r2Card)
	}

	// 3. 商户组 30 配置 PIX->PIX_C -> 商户组优先级高于代理链
	withGroup := append(append([]router.MerchantPolicy{}, withSubAgent...), router.MerchantPolicy{
		TargetType: router.PolicyTargetGroup, TargetID: 30, ChannelProductID: 3, ChannelCode: "CH_C", MethodCode: "PIX", Currency: "BRL", PolicyType: 1, AllowFailover: true, WeightOverride: -1,
	})
	r3 := router.EvaluateRoute(router.RouteInput{
		BizType: 1, MerchantID: 1001, GroupIDs: []uint64{30}, AgentChain: []uint64{20, 10}, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: decimal.RequireFromString("100"),
	}, pool, withGroup, nil)
	if len(r3) != 1 || r3[0].ProductCode != "PIX_C" || r3[0].PolicyScope != router.PolicyScopeGroup {
		t.Fatalf("expected group PIX_C to override agent chain, got %+v", r3)
	}

	// 4. 商户 1001 自身配置 PIX->PIX_D -> 商户自身最高优先级覆盖商户组与代理链，同时 CARD 仍继承代理
	withMerchant := append(append([]router.MerchantPolicy{}, withGroup...), router.MerchantPolicy{
		TargetType: router.PolicyTargetMerchant, TargetID: 1001, ChannelProductID: 4, ChannelCode: "CH_D", MethodCode: "PIX", Currency: "BRL", PolicyType: 1, AllowFailover: true, WeightOverride: -1,
	})
	r4Pix := router.EvaluateRoute(router.RouteInput{
		BizType: 1, MerchantID: 1001, GroupIDs: []uint64{30}, AgentChain: []uint64{20, 10}, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: decimal.RequireFromString("100"),
	}, pool, withMerchant, nil)
	if len(r4Pix) != 1 || r4Pix[0].ProductCode != "PIX_D" || r4Pix[0].PolicyScope != router.PolicyScopeMerchant {
		t.Fatalf("expected merchant PIX_D to override group & agent, got %+v", r4Pix)
	}
	r4Card := router.EvaluateRoute(router.RouteInput{
		BizType: 1, MerchantID: 1001, GroupIDs: []uint64{30}, AgentChain: []uint64{20, 10}, MethodCode: "CARD", CountryCode: "BR", Currency: "BRL", Amount: decimal.RequireFromString("100"),
	}, pool, withMerchant, nil)
	if len(r4Card) != 1 || r4Card[0].ProductCode != "CARD_A" || r4Card[0].PolicyScope != router.PolicyScopeAgent {
		t.Fatalf("expected CARD to keep inheriting agent CARD_A even after merchant overrode PIX, got %+v", r4Card)
	}

	// 5. 顶层代理拉黑 CH_D (PolicyType=2) -> 黑名单全链路叠加生效，商户即使自选也不可穿透
	withBlacklist := append(append([]router.MerchantPolicy{}, withMerchant...), router.MerchantPolicy{
		TargetType: router.PolicyTargetAgent, TargetID: 10, ChannelCode: "CH_D", MethodCode: "PIX", Currency: "BRL", PolicyType: 2, WeightOverride: -1,
	})
	r5 := router.EvaluateRoute(router.RouteInput{
		BizType: 1, MerchantID: 1001, GroupIDs: []uint64{30}, AgentChain: []uint64{20, 10}, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: decimal.RequireFromString("100"),
	}, pool, withBlacklist, nil)
	if len(r5) != 0 {
		t.Fatalf("expected root agent blacklist to block CH_D across hierarchy, got %+v", r5)
	}
}
