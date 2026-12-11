package channel_test

import (
	"testing"

	"github.com/shopspring/decimal"

	"trade_go/app/channel/router"
)

func makeTestCandidates() []router.ProductCandidate {
	return []router.ProductCandidate{
		{
			ChannelID:       1,
			ProductID:       101,
			ProductCode:     "PROD_A",
			ProductName:     "通道 A 主力",
			AccountID:       11,
			ChannelCode:     "CH_A",
			AccountCode:     "ACC_A",
			MethodCode:      "PIX",
			Currency:        "BRL",
			ProductPriority: 10,
			DefaultWeight:   100,
			EstimatedFee:    decimal.RequireFromString("3.50"),
			SuccessRate:     decimal.RequireFromString("0.92"),
			SampleCount:     100,
			AvgLatencyMs:    620,
			ConsecFails:     0,
			AvailableBalance: decimal.RequireFromString("5000.00"),
			HasBalance:      true,
			ChannelEnabled:  true,
			AccountEnabled:  true,
			ProductEnabled:  true,
		},
		{
			ChannelID:       2,
			ProductID:       102,
			ProductCode:     "PROD_B",
			ProductName:     "通道 B 备选",
			AccountID:       12,
			ChannelCode:     "CH_B",
			AccountCode:     "ACC_B",
			MethodCode:      "PIX",
			Currency:        "BRL",
			ProductPriority: 20,
			DefaultWeight:   100,
			EstimatedFee:    decimal.RequireFromString("1.80"),
			SuccessRate:     decimal.RequireFromString("0.98"),
			SampleCount:     100,
			AvgLatencyMs:    280,
			ConsecFails:     1,
			AvailableBalance: decimal.RequireFromString("18000.00"),
			HasBalance:      true,
			ChannelEnabled:  true,
			AccountEnabled:  true,
			ProductEnabled:  true,
		},
		{
			ChannelID:       3,
			ProductID:       103,
			ProductCode:     "PROD_C",
			ProductName:     "通道 C 隔离",
			AccountID:       13,
			ChannelCode:     "CH_C",
			AccountCode:     "ACC_C",
			MethodCode:      "PIX",
			Currency:        "BRL",
			ProductPriority: 30,
			DefaultWeight:   100,
			EstimatedFee:    decimal.RequireFromString("2.40"),
			SuccessRate:     decimal.RequireFromString("0.80"),
			SampleCount:     50,
			AvgLatencyMs:    950,
			ConsecFails:     4,
			AvailableBalance: decimal.RequireFromString("1000.00"),
			HasBalance:      true,
			ChannelEnabled:  true,
			AccountEnabled:  true,
			ProductEnabled:  true,
		},
	}
}

// TestEvaluateRouteWithPolicyTierPriority 验证 4 级路由裁决顺序：
// 商户专属规则 > 商户组专属路由 > 商户组按币种绑定的策略模板 > 币种默认兜底模板。
func TestEvaluateRouteWithPolicyTierPriority(t *testing.T) {
	pool := makeTestCandidates()
	state := router.NewDispatchState()

	routePolicies := []router.RoutePolicySpec{
		{
			PolicyID:           1,
			PolicyCode:         "POL_DEF",
			PolicyName:         "BRL 默认主力模板",
			BizType:            1,
			Currency:           "BRL",
			IsDefault:          true,
			SkipOpenCB:         true,
			SkipLimitExceeded:  true,
			SkipOffHours:       true,
			AutoFailover:       true,
			MaxFailoverRetries: 2,
			Status:             1,
			Rules: []router.RouteRuleSpec{
				{
					RuleCode:       "R_DEF",
					RuleName:       "默认 PIX",
					MethodCode:     "PIX",
					Currency:       "BRL",
					Strategy:       router.RouteStrategyPriority,
					EnableFailover: true,
					Targets:        []router.RouteRuleTargetSpec{{ProductID: 101, Sort: 1}},
				},
			},
		},
		{
			PolicyID:           2,
			PolicyCode:         "POL_TRIAL",
			PolicyName:         "BRL 试跑隔离模板",
			BizType:            1,
			Currency:           "BRL",
			IsDefault:          false,
			SkipOpenCB:         true,
			SkipLimitExceeded:  true,
			SkipOffHours:       true,
			AutoFailover:       false,
			MaxFailoverRetries: 0,
			Status:             1,
			Rules: []router.RouteRuleSpec{
				{
					RuleCode:   "R_TRIAL",
					RuleName:   "试跑 PIX",
					MethodCode: "PIX",
					Currency:   "BRL",
					Strategy:   router.RouteStrategyPriority,
					Targets:    []router.RouteRuleTargetSpec{{ProductID: 103, Sort: 1}},
				},
			},
		},
	}
	bindings := []router.RoutePolicyBindingSpec{
		{BindingID: 1, GroupID: 10, BizType: 1, Currency: "BRL", PolicyID: 2, Priority: 10, Status: 1},
	}
	groupRule := router.RouteRuleSpec{
		RuleCode:       "R_GRP_EX",
		RuleName:       "组专属 B",
		TargetType:     2,
		TargetID:       20,
		MethodCode:     "PIX",
		Currency:       "BRL",
		Strategy:       router.RouteStrategyPriority,
		EnableFailover: true,
		Targets:        []router.RouteRuleTargetSpec{{ProductID: 102, Sort: 1}},
	}
	merchantRule := router.RouteRuleSpec{
		RuleCode:       "R_MCH_EX",
		RuleName:       "商户专属 A",
		TargetType:     3,
		TargetID:       9001,
		MethodCode:     "PIX",
		Currency:       "BRL",
		Strategy:       router.RouteStrategyPriority,
		EnableFailover: true,
		Targets:        []router.RouteRuleTargetSpec{{ProductID: 101, Sort: 1}},
	}

	// 1. 普通无分组商户命中币种默认兜底模板 -> PROD_A
	rDef := router.EvaluateRouteWithPolicy(
		router.RouteInput{BizType: 1, MerchantID: 9002, MethodCode: "PIX", Currency: "BRL", Amount: decimal.NewFromInt(100)},
		pool, nil, nil, routePolicies, bindings, state, false,
	)
	if rDef.HitSource != "DEFAULT_POLICY" || len(rDef.Candidates) != 1 || rDef.Candidates[0].ProductCode != "PROD_A" {
		t.Fatalf("expected DEFAULT_POLICY -> PROD_A, got %+v", rDef)
	}

	// 2. 在观察组 10（绑定试跑模板）的商户 -> 走 POL_TRIAL -> PROD_C（且自动禁止切备）
	rBound := router.EvaluateRouteWithPolicy(
		router.RouteInput{BizType: 1, MerchantID: 9002, GroupIDs: []uint64{10}, MethodCode: "PIX", Currency: "BRL", Amount: decimal.NewFromInt(100)},
		pool, nil, nil, routePolicies, bindings, state, false,
	)
	if rBound.HitSource != "GROUP_POLICY" || len(rBound.Candidates) != 1 || rBound.Candidates[0].ProductCode != "PROD_C" || rBound.Candidates[0].AllowFailover {
		t.Fatalf("expected GROUP_POLICY -> PROD_C without failover, got %+v", rBound)
	}

	// 3. 组专属产品路由（Group 20）优先于组绑定模板（Group 10） -> PROD_B
	rGrpEx := router.EvaluateRouteWithPolicy(
		router.RouteInput{BizType: 1, MerchantID: 9002, GroupIDs: []uint64{10, 20}, MethodCode: "PIX", Currency: "BRL", Amount: decimal.NewFromInt(100)},
		pool, nil, []router.RouteRuleSpec{groupRule}, routePolicies, bindings, state, false,
	)
	if rGrpEx.HitSource != "GROUP_RULE" || len(rGrpEx.Candidates) != 1 || rGrpEx.Candidates[0].ProductCode != "PROD_B" {
		t.Fatalf("expected GROUP_RULE -> PROD_B, got %+v", rGrpEx)
	}

	// 4. 商户专属规则（9001）高于一切分组与模板 -> PROD_A
	rMchEx := router.EvaluateRouteWithPolicy(
		router.RouteInput{BizType: 1, MerchantID: 9001, GroupIDs: []uint64{10, 20}, MethodCode: "PIX", Currency: "BRL", Amount: decimal.NewFromInt(100)},
		pool, nil, []router.RouteRuleSpec{groupRule, merchantRule}, routePolicies, bindings, state, false,
	)
	if rMchEx.HitSource != "MERCHANT_RULE" || len(rMchEx.Candidates) != 1 || rMchEx.Candidates[0].ProductCode != "PROD_A" {
		t.Fatalf("expected MERCHANT_RULE -> PROD_A, got %+v", rMchEx)
	}
}

// TestEvaluateRouteAllEightStrategies 验证全部 8 种调度切换算法的排序与状态分发行为，以及 dryRun 无副作用隔离。
func TestEvaluateRouteAllEightStrategies(t *testing.T) {
	pool := makeTestCandidates()
	in := router.RouteInput{BizType: 1, MerchantID: 1, MethodCode: "PIX", Currency: "BRL", Amount: decimal.NewFromInt(100)}

	runWithStrategy := func(strategy int64, targets []router.RouteRuleTargetSpec, state *router.DispatchState, dryRun bool, biz int32) router.RouteSimulationResult {
		reqIn := in
		reqIn.BizType = biz
		pol := []router.RoutePolicySpec{{
			PolicyID:           1,
			PolicyCode:         "P1",
			PolicyName:         "P1",
			BizType:            int64(biz),
			Currency:           "BRL",
			IsDefault:          true,
			SkipOpenCB:         true,
			SkipLimitExceeded:  true,
			SkipOffHours:       true,
			SkipLowBalance:     true,
			AutoFailover:       true,
			MaxFailoverRetries: 2,
			Status:             1,
			Rules: []router.RouteRuleSpec{{
				RuleCode:        "R1",
				RuleName:        "R1",
				MethodCode:      "PIX",
				Currency:        "BRL",
				Strategy:        strategy,
				ConsecSwitchCnt: 3,
				Targets:         targets,
			}},
		}}
		return router.EvaluateRouteWithPolicy(reqIn, pool, nil, nil, pol, nil, state, dryRun)
	}

	// 1. 主备顺序容灾：严格按 Sort P1(B) -> P2(A)
	r1 := runWithStrategy(router.RouteStrategyPriority, []router.RouteRuleTargetSpec{
		{ProductID: 102, Sort: 1, Weight: 10},
		{ProductID: 101, Sort: 2, Weight: 90},
	}, router.NewDispatchState(), false, 1)
	if r1.Candidates[0].ProductCode != "PROD_B" || r1.Candidates[1].ProductCode != "PROD_A" {
		t.Fatalf("FAILOVER order mismatch: %+v", r1.Candidates)
	}

	// 2. 加权分流（SWRR 70/30）：连续 100 笔精准产出 70 笔 PROD_A 和 30 笔 PROD_B
	swrrState := router.NewDispatchState()
	counts := map[string]int{}
	swrrTargets := []router.RouteRuleTargetSpec{
		{ProductID: 101, Sort: 1, Weight: 70},
		{ProductID: 102, Sort: 2, Weight: 30},
	}
	for i := 0; i < 100; i++ {
		res := runWithStrategy(router.RouteStrategyWeighted, swrrTargets, swrrState, false, 1)
		counts[res.Candidates[0].ProductCode]++
	}
	if counts["PROD_A"] != 70 || counts["PROD_B"] != 30 {
		t.Fatalf("expected SWRR 70/30 split over 100 calls, got %+v", counts)
	}
	// dryRun=true 不修改已有 SWRR 权重状态
	beforeDry := runWithStrategy(router.RouteStrategyWeighted, swrrTargets, swrrState, true, 1).Candidates[0].ProductCode
	afterDry := runWithStrategy(router.RouteStrategyWeighted, swrrTargets, swrrState, true, 1).Candidates[0].ProductCode
	if beforeDry != afterDry {
		t.Fatalf("dryRun SWRR should not advance live state: %s vs %s", beforeDry, afterDry)
	}

	// 3. 成本最低优先：PROD_B (1.80) < PROD_C (2.40) < PROD_A (3.50)
	allTargets := []router.RouteRuleTargetSpec{
		{ProductID: 101, Sort: 1, Weight: 100},
		{ProductID: 102, Sort: 2, Weight: 100},
		{ProductID: 103, Sort: 3, Weight: 100},
	}
	r3 := runWithStrategy(router.RouteStrategyLowestCost, allTargets, router.NewDispatchState(), false, 1)
	if r3.Candidates[0].ProductCode != "PROD_B" || r3.Candidates[1].ProductCode != "PROD_C" || r3.Candidates[2].ProductCode != "PROD_A" {
		t.Fatalf("LOWEST_COST order mismatch: %+v", r3.Candidates)
	}

	// 4. 成功率优先：PROD_B (0.98) > PROD_A (0.92) > PROD_C (0.80)
	r4 := runWithStrategy(router.RouteStrategySuccessRate, allTargets, router.NewDispatchState(), false, 1)
	if r4.Candidates[0].ProductCode != "PROD_B" || r4.Candidates[1].ProductCode != "PROD_A" {
		t.Fatalf("SUCCESS_RATE order mismatch: %+v", r4.Candidates)
	}

	// 5. 顺序轮询：A -> B -> C -> A
	rrState := router.NewDispatchState()
	var rrSeq []string
	for i := 0; i < 4; i++ {
		rrSeq = append(rrSeq, runWithStrategy(router.RouteStrategyRoundRobin, allTargets, rrState, false, 1).Candidates[0].ProductCode)
	}
	if rrSeq[0] != "PROD_A" || rrSeq[1] != "PROD_B" || rrSeq[2] != "PROD_C" || rrSeq[3] != "PROD_A" {
		t.Fatalf("ROUND_ROBIN sequence mismatch: %v", rrSeq)
	}
	if simRR := runWithStrategy(router.RouteStrategyRoundRobin, allTargets, rrState, true, 1).Candidates[0].ProductCode; simRR != "PROD_B" {
		t.Fatalf("dryRun ROUND_ROBIN expected next PROD_B without mutation, got %s", simRR)
	}
	if nextLive := runWithStrategy(router.RouteStrategyRoundRobin, allTargets, rrState, false, 1).Candidates[0].ProductCode; nextLive != "PROD_B" {
		t.Fatalf("live ROUND_ROBIN after dryRun expected PROD_B, got %s", nextLive)
	}

	// 6. 延迟最低优先：PROD_B (280ms) < PROD_A (620ms) < PROD_C (950ms)
	r6 := runWithStrategy(router.RouteStrategyLowestLatency, allTargets, router.NewDispatchState(), false, 1)
	if r6.Candidates[0].ProductCode != "PROD_B" || r6.Candidates[1].ProductCode != "PROD_A" {
		t.Fatalf("LOWEST_LATENCY order mismatch: %+v", r6.Candidates)
	}

	// 7. 连续失败切换（阈值 3 笔）：PROD_C 连败 4 笔被降权置后，尽管排位 Sort=1
	r7 := runWithStrategy(router.RouteStrategyConsecFailSwitch, []router.RouteRuleTargetSpec{
		{ProductID: 103, Sort: 1},
		{ProductID: 101, Sort: 2},
	}, router.NewDispatchState(), false, 1)
	if r7.Candidates[0].ProductCode != "PROD_A" || r7.Candidates[1].ProductCode != "PROD_C" {
		t.Fatalf("CONSEC_FAIL_SWITCH demotion mismatch: %+v", r7.Candidates)
	}

	// 8. 通道余额优先（代付专用）：PROD_B (18000) > PROD_A (5000) > PROD_C (1000)
	r8 := runWithStrategy(router.RouteStrategyBalanceFirst, allTargets, router.NewDispatchState(), false, 2)
	if r8.Candidates[0].ProductCode != "PROD_B" || r8.Candidates[1].ProductCode != "PROD_A" {
		t.Fatalf("BALANCE_FIRST order mismatch: %+v", r8.Candidates)
	}
	if len(r8.TraceSteps) != 5 {
		t.Fatalf("expected 5 structured trace steps, got %d", len(r8.TraceSteps))
	}
}

// TestEvaluateRouteAdmissionSwitchesAndCustomCBRate 验证模板准入开关（熔断/限额/营业时段）与规则级独立熔断成功率。
func TestEvaluateRouteAdmissionSwitchesAndCustomCBRate(t *testing.T) {
	pool := makeTestCandidates()
	pool[0].CircuitOpen = true
	pool[0].CircuitReason = "连败熔断"
	// pool[2] SuccessRate = 0.80

	in := router.RouteInput{BizType: 1, MerchantID: 1, MethodCode: "PIX", Currency: "BRL", Amount: decimal.NewFromInt(100)}
	pol := []router.RoutePolicySpec{{
		PolicyID:          1,
		PolicyCode:        "POL_STRICT",
		PolicyName:        "严格过滤模板",
		BizType:           1,
		Currency:          "BRL",
		IsDefault:         true,
		SkipOpenCB:        true,
		SkipLimitExceeded: true,
		SkipOffHours:      true,
		AutoFailover:      true,
		Status:            1,
		Rules: []router.RouteRuleSpec{{
			RuleCode:     "R_STRICT",
			RuleName:     "规则级 85% 阈值",
			MethodCode:   "PIX",
			Currency:     "BRL",
			Strategy:     router.RouteStrategyPriority,
			CustomCbRate: decimal.RequireFromString("0.85"),
			Targets: []router.RouteRuleTargetSpec{
				{ProductID: 101, Sort: 1},
				{ProductID: 102, Sort: 2},
				{ProductID: 103, Sort: 3},
			},
		}},
	}}

	res := router.EvaluateRouteWithPolicy(in, pool, nil, nil, pol, nil, router.NewDispatchState(), false)
	if len(res.Candidates) != 1 || res.Candidates[0].ProductCode != "PROD_B" {
		t.Fatalf("expected only PROD_B (PROD_A circuit open, PROD_C below 85%%), got %+v", res.Candidates)
	}

	// 关闭 SkipOpenCB 后，PROD_A 应被放行并按 Sort=1 排第一
	pol[0].SkipOpenCB = false
	resNoSkipCB := router.EvaluateRouteWithPolicy(in, pool, nil, nil, pol, nil, router.NewDispatchState(), false)
	if len(resNoSkipCB.Candidates) != 2 || resNoSkipCB.Candidates[0].ProductCode != "PROD_A" {
		t.Fatalf("expected PROD_A allowed when SkipOpenCB=false, got %+v", resNoSkipCB.Candidates)
	}
}

// TestEvaluateRouteScopeCheckSwitch 验证代付场景下「校验三方能力交集」开关生效：开启拦截，关闭放行。
func TestEvaluateRouteScopeCheckSwitch(t *testing.T) {
	pool := makeTestCandidates()
	pool[0].ScopeBlocked = true
	pool[0].ScopeReason = "国家不在三方交集内"
	pool[0].SupportedCountriesCSV = "US"

	payoutIn := router.RouteInput{BizType: 2, MerchantID: 1, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", Amount: decimal.NewFromInt(100)}
	payoutPol := []router.RoutePolicySpec{{
		PolicyID:          2,
		PolicyCode:        "POL_PO_SCOPE",
		PolicyName:        "代付交集开关校验",
		BizType:           2,
		Currency:          "BRL",
		IsDefault:         true,
		CheckProductScope: true,
		Status:            1,
	}}
	resStrict := router.EvaluateRouteWithPolicy(payoutIn, pool, nil, nil, payoutPol, nil, router.NewDispatchState(), false)
	for _, c := range resStrict.Candidates {
		if c.ProductCode == "PROD_A" {
			t.Fatalf("expected PROD_A filtered when CheckProductScope=true in payout, got %+v", resStrict.Candidates)
		}
	}

	payoutPol[0].CheckProductScope = false
	resBypass := router.EvaluateRouteWithPolicy(payoutIn, pool, nil, nil, payoutPol, nil, router.NewDispatchState(), false)
	foundA := false
	for _, c := range resBypass.Candidates {
		if c.ProductCode == "PROD_A" {
			foundA = true
			break
		}
	}
	if !foundA {
		t.Fatalf("expected PROD_A allowed when CheckProductScope=false in payout, got %+v", resBypass.Candidates)
	}
}
