package router

import (
	"fmt"
	"sort"
	"strings"

	"github.com/shopspring/decimal"
)

// RoutePolicySpec 描述一套完整的分业务方向、分币种的智能路由策略模板及其产品规则明细。
type RoutePolicySpec struct {
	PolicyID           int64
	PolicyCode         string
	PolicyName         string
	BizType            int64
	Currency           string
	IsDefault          bool
	CheckProductScope  bool
	SkipOpenCB         bool
	SkipLimitExceeded  bool
	SkipOffHours       bool
	SkipLowBalance     bool
	PreferDrainPayout  bool
	AutoFailover       bool
	MaxFailoverRetries int32
	Status             int64 // 1:启用; 2:停用
	Description        string
	Rules              []RouteRuleSpec
}

// RoutePolicyBindingSpec 描述商户分组在指定业务方向与币种下绑定的策略模板。
type RoutePolicyBindingSpec struct {
	BindingID int64
	GroupID   int64
	BizType   int64
	Currency  string
	PolicyID  int64
	Priority  int64
	Status    int64
}

// RouteTraceCandidate 记录单个候选通道在选路追踪步骤中的放行或淘汰详情（供模拟演练展示）。
type RouteTraceCandidate struct {
	ProductID   int64  `json:"product_id"`
	ProductCode string `json:"product_code"`
	ProductName string `json:"product_name"`
	ChannelCode string `json:"channel_code"`
	AccountCode string `json:"account_code"`
	Passed      bool   `json:"passed"`
	Reason      string `json:"reason"`
	Detail      string `json:"detail"`
}

// RouteTraceStep 记录模拟演练单个决策阶段的名称、说明与候选处理明细。
type RouteTraceStep struct {
	Step       int32                 `json:"step"`
	Title      string                `json:"title"`
	Summary    string                `json:"summary"`
	Candidates []RouteTraceCandidate `json:"candidates"`
}

// RouteSimulationResult 汇总一次带策略模板裁决的选路结果及全链路追踪日志。
type RouteSimulationResult struct {
	HitSource         string              `json:"hit_source"`
	HitPolicyCode     string              `json:"hit_policy_code"`
	HitPolicyName     string              `json:"hit_policy_name"`
	HitRuleCode       string              `json:"hit_rule_code"`
	HitRuleName       string              `json:"hit_rule_name"`
	DispatchStrategy  int64               `json:"dispatch_strategy"`
	AutoFailover      bool                `json:"auto_failover"`
	MaxFailoverRetry  int32               `json:"max_failover_retries"`
	Candidates        []SelectedCandidate `json:"candidates"`
	TraceSteps        []RouteTraceStep    `json:"trace_steps"`
}

// EvaluateRouteWithPolicy 执行原型完整的 4 级路由裁决（商户策略 > 商户组专属路由 > 商户组绑定模板 > 默认兜底模板 > 产品默认权重）
// 与 8 种调度算法排序，并生成无副作用的模拟演练追踪步骤。
func EvaluateRouteWithPolicy(
	in RouteInput,
	pool []ProductCandidate,
	merchantPolicies []MerchantPolicy,
	standaloneRules []RouteRuleSpec,
	routePolicies []RoutePolicySpec,
	groupBindings []RoutePolicyBindingSpec,
	state *DispatchState,
	dryRun bool,
) RouteSimulationResult {
	method := strings.ToUpper(strings.TrimSpace(in.MethodCode))
	country := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	cardBIN := strings.TrimSpace(in.CardBIN)

	excluded := make(map[string]struct{}, len(in.ExcludeChannels))
	for _, ex := range in.ExcludeChannels {
		if norm := strings.ToUpper(strings.TrimSpace(ex)); norm != "" {
			excluded[norm] = struct{}{}
		}
	}

	// 1. 确定本次生效的策略模板（先看商户组按币种绑定，再回落该业务方向+币种的默认兜底模板）
	boundPolicy, defaultPolicy := resolveActiveRoutePolicies(in.BizType, currency, in.GroupIDs, routePolicies, groupBindings)
	effectivePolicy := boundPolicy
	if effectivePolicy == nil {
		effectivePolicy = defaultPolicy
	}

	checkProductScope := true
	skipOpenCB := true
	skipLimitExceeded := true
	skipOffHours := true
	skipLowBalance := in.BizType == 2
	preferDrainPayout := in.BizType == 2
	defaultAutoFailover := in.BizType == 1
	maxFailoverRetries := int32(2)
	if effectivePolicy != nil {
		checkProductScope = effectivePolicy.CheckProductScope
		skipOpenCB = effectivePolicy.SkipOpenCB
		skipLimitExceeded = effectivePolicy.SkipLimitExceeded
		skipOffHours = effectivePolicy.SkipOffHours
		skipLowBalance = effectivePolicy.SkipLowBalance
		preferDrainPayout = effectivePolicy.PreferDrainPayout
		defaultAutoFailover = effectivePolicy.AutoFailover
		maxFailoverRetries = effectivePolicy.MaxFailoverRetries
		if !defaultAutoFailover {
			maxFailoverRetries = 0
		}
	}

	// Step 1: 基础资质与能力过滤（启用状态、国家/币种/方式、排除列表）
	step1Rows := make([]RouteTraceCandidate, 0, len(pool))
	baseEligible := make([]ProductCandidate, 0, len(pool))
	for _, c := range pool {
		tc := RouteTraceCandidate{
			ProductID:   c.ProductID,
			ProductCode: c.ProductCode,
			ProductName: c.ProductName,
			ChannelCode: c.ChannelCode,
			AccountCode: c.AccountCode,
		}
		var dropReason string
		switch {
		case !c.ChannelEnabled || !c.AccountEnabled || !c.ProductEnabled:
			dropReason = "通道、MID 或产品处于停用状态"
		case isExcludedCandidate(c, excluded):
			dropReason = "在排除通道列表中"
		case checkProductScope && (!MatchesScopeCSV(c.SupportedCountriesCSV, country) || !MatchesScopeCSV(c.SupportedCurrenciesCSV, currency)):
			dropReason = "超出通道支持的国家或币种范围"
		case checkProductScope && c.ScopeBlocked:
			dropReason = nonEmptyStr(c.ScopeReason, "超出通道 ∩ 适配器 ∩ 支付方式能力范围")
		case c.CountryCode != "" && country != "" && !strings.EqualFold(c.CountryCode, country):
			dropReason = fmt.Sprintf("产品限定国家 %s，不匹配请求 %s", c.CountryCode, country)
		case c.Currency != "" && currency != "" && !strings.EqualFold(c.Currency, currency):
			dropReason = fmt.Sprintf("产品限定币种 %s，不匹配请求 %s", c.Currency, currency)
		case method != "" && c.MethodCode != "" && !strings.EqualFold(c.MethodCode, method):
			dropReason = fmt.Sprintf("支付方式 %s 不匹配请求 %s", c.MethodCode, method)
		}
		if dropReason != "" {
			tc.Passed = false
			tc.Reason = dropReason
			step1Rows = append(step1Rows, tc)
			continue
		}
		tc.Passed = true
		tc.Reason = "基础资质与能力匹配"
		step1Rows = append(step1Rows, tc)
		baseEligible = append(baseEligible, c)
	}

	// Step 2: 模板准入过滤（熔断 / 金额与日限额 / 营业时间 / 代付实时余额）
	step2Rows := make([]RouteTraceCandidate, 0, len(baseEligible))
	eligible := make([]ProductCandidate, 0, len(baseEligible))
	for _, c := range baseEligible {
		tc := RouteTraceCandidate{
			ProductID:   c.ProductID,
			ProductCode: c.ProductCode,
			ProductName: c.ProductName,
			ChannelCode: c.ChannelCode,
			AccountCode: c.AccountCode,
		}
		var dropReason string
		if skipOpenCB && c.CircuitOpen {
			dropReason = nonEmptyStr(c.CircuitReason, "通道处于熔断 OPEN 或半开限流状态")
		} else if skipLimitExceeded && !amountInRange(in.Amount, c.MinAmount, c.MaxAmount, c.FixedAmountsCSV) {
			dropReason = "交易金额不符合产品单笔区间或固定面额限制"
		} else if skipLimitExceeded && c.LimitExceeded {
			dropReason = nonEmptyStr(c.LimitReason, "超出账号或产品日/月交易限额")
		} else if skipOffHours && c.OffHoursBlocked {
			dropReason = nonEmptyStr(c.OffHoursReason, "当前处于定时维护或非营业时段")
		} else if skipLowBalance && c.LowBalanceBlocked {
			dropReason = nonEmptyStr(c.LowBalanceReason, "通道可用余额不足或超出水位轮循限制")
		}
		if dropReason != "" {
			tc.Passed = false
			tc.Reason = dropReason
			step2Rows = append(step2Rows, tc)
			continue
		}
		tc.Passed = true
		tc.Reason = "准入安检通过"
		if c.HasBalance {
			tc.Detail = fmt.Sprintf("余额 %s | 耗时 %dms | 成功率 %s%%", c.AvailableBalance.StringFixed(2), c.AvgLatencyMs, c.SuccessRate.Mul(decimal.NewFromInt(100)).StringFixed(1))
		} else {
			tc.Detail = fmt.Sprintf("耗时 %dms | 连续失败 %d", c.AvgLatencyMs, c.ConsecFails)
		}
		step2Rows = append(step2Rows, tc)
		eligible = append(eligible, c)
	}

	// Step 3: 商户 / 商户组 / 代理通道黑白名单与锁定策略（t_merchant_channel_policy）
	applicablePolicies := make([]MerchantPolicy, 0, len(merchantPolicies))
	for _, p := range merchantPolicies {
		if p.MethodCode != "" && method != "" && !strings.EqualFold(p.MethodCode, method) {
			continue
		}
		if p.Currency != "" && currency != "" && !strings.EqualFold(p.Currency, currency) {
			continue
		}
		if p.TargetType <= 0 {
			p.TargetType = PolicyTargetMerchant
			if p.TargetID == 0 {
				p.TargetID = in.MerchantID
			}
		}
		applicablePolicies = append(applicablePolicies, p)
	}
	tiers := buildPolicyTiers(in, applicablePolicies)
	var (
		blacklists      []MerchantPolicy
		winningScope    = PolicyScopeGlobal
		winningPolicies []MerchantPolicy
		hasLocked       bool
		hasWhitelist    bool
		weightPolicies  []MerchantPolicy
	)
	for _, tier := range tiers {
		for _, p := range tier.policies {
			if p.PolicyType == 2 {
				blacklists = append(blacklists, p)
			}
			if p.PolicyType == 3 {
				weightPolicies = append(weightPolicies, p)
			}
		}
		if len(winningPolicies) == 0 {
			var tierDesignated []MerchantPolicy
			for _, p := range tier.policies {
				if p.PolicyType == 4 || p.PolicyType == 1 {
					tierDesignated = append(tierDesignated, p)
					if p.PolicyType == 4 {
						hasLocked = true
					} else {
						hasWhitelist = true
					}
				}
			}
			if len(tierDesignated) > 0 {
				winningScope = tier.name
				winningPolicies = tierDesignated
			}
		}
	}

	type scoredCandidate struct {
		cand          SelectedCandidate
		productID     int64
		accountID     int64
		forcedWeight  *int64
		estimatedFee  decimal.Decimal
		successRate   decimal.Decimal
		sampleCount   int64
		avgLatencyMs  int64
		consecFails   int64
		availBalance  decimal.Decimal
		hasBalance    bool
		drainPriority bool
		locked        bool
		ruleMatched   bool
		policyApplied bool
	}

	step3Rows := make([]RouteTraceCandidate, 0, len(eligible))
	items := make([]scoredCandidate, 0, len(eligible))
	for _, c := range eligible {
		tc := RouteTraceCandidate{
			ProductID:   c.ProductID,
			ProductCode: c.ProductCode,
			ProductName: c.ProductName,
			ChannelCode: c.ChannelCode,
			AccountCode: c.AccountCode,
		}
		blacklisted := false
		for _, bl := range blacklists {
			if policyMatchesCandidate(bl, c) {
				blacklisted = true
				break
			}
		}
		if blacklisted {
			tc.Passed = false
			tc.Reason = "命中商户/代理通道黑名单禁止"
			step3Rows = append(step3Rows, tc)
			continue
		}

		weight := c.DefaultWeight
		if weight <= 0 {
			weight = 100
		}
		prodPrio := c.ProductPriority
		if prodPrio <= 0 {
			prodPrio = 100
		}
		allowFailover := defaultAutoFailover
		policySetFailover := false
		lockedMatch := false
		whitelistMatch := false

		for _, p := range winningPolicies {
			if !policyMatchesCandidate(p, c) {
				continue
			}
			switch p.PolicyType {
			case 4:
				lockedMatch = true
				allowFailover = false
				policySetFailover = true
				if p.WeightOverride >= 0 {
					weight = p.WeightOverride
				}
			case 1:
				whitelistMatch = true
				if !lockedMatch {
					allowFailover = p.AllowFailover
					policySetFailover = true
					if p.WeightOverride >= 0 {
						weight = p.WeightOverride
					}
				}
			}
		}
		if hasLocked && !lockedMatch {
			tc.Passed = false
			tc.Reason = fmt.Sprintf("未在 %s 锁定通道内", winningScope)
			step3Rows = append(step3Rows, tc)
			continue
		}
		if !hasLocked && hasWhitelist && !whitelistMatch {
			tc.Passed = false
			tc.Reason = fmt.Sprintf("未在 %s 指定白名单通道池内", winningScope)
			step3Rows = append(step3Rows, tc)
			continue
		}
		if !policySetFailover {
			for _, wp := range weightPolicies {
				if policyMatchesCandidate(wp, c) {
					allowFailover = wp.AllowFailover
					policySetFailover = true
					if wp.WeightOverride >= 0 {
						weight = wp.WeightOverride
					}
					break
				}
			}
		}

		succRate := c.SuccessRate
		if !succRate.IsPositive() && c.SampleCount == 0 {
			succRate = decimal.NewFromInt(1)
		}
		maxRetries := maxFailoverRetries
		if lockedMatch || !allowFailover {
			maxRetries = 0
		}

		effectiveForcedWeight := resolveForcedWeight(c.ForcedWeight, skipOffHours, c.ScheduleDegradeWeight, skipOpenCB, c.CircuitDegradeWeight)
		effectiveDrain := preferDrainPayout && c.DrainPriority

		tc.Passed = true
		tc.Reason = fmt.Sprintf("策略层级 %s 放行", winningScope)
		step3Rows = append(step3Rows, tc)

		items = append(items, scoredCandidate{
			cand: SelectedCandidate{
				ProductID:                c.ProductID,
				ProductCode:              c.ProductCode,
				ProductName:              c.ProductName,
				AccountID:                c.AccountID,
				ChannelCode:              c.ChannelCode,
				AccountCode:              c.AccountCode,
				AdapterCode:              c.AdapterCode,
				CallbackDomain:           c.CallbackDomain,
				ReturnDomain:             c.ReturnDomain,
				CheckoutDomain:           c.CheckoutDomain,
				SupportPartialAutoRefund: c.SupportPartialAutoRefund,
				AllowFailover:            allowFailover,
				MaxFailoverRetries:       maxRetries,
				EffectiveWeight:          weight,
				SortOrder:                1000,
				ProductPriority:          prodPrio,
				PolicyScope:              winningScope,
				DrainPriority:            effectiveDrain,
			},
			productID:     c.ProductID,
			accountID:     c.AccountID,
			forcedWeight:  effectiveForcedWeight,
			estimatedFee:  c.EstimatedFee,
			successRate:   succRate,
			sampleCount:   c.SampleCount,
			avgLatencyMs:  c.AvgLatencyMs,
			consecFails:   c.ConsecFails,
			availBalance:  c.AvailableBalance,
			hasBalance:    c.HasBalance,
			drainPriority: effectiveDrain,
			locked:        lockedMatch,
			policyApplied: policySetFailover,
		})
	}

	// Step 4: 按 4 级裁决顺序查找最高优先级路由规则
	// ① 商户专属规则 -> ② 商户组专属路由 -> ③ 商户组绑定的策略模板 -> ④ 币种默认兜底模板 / 兼容独立全局规则 -> ⑤ 产品默认权重兜底
	hitSource, hitPolicy, matchedRule := resolveWinningRule(
		in, method, country, currency, cardBIN,
		standaloneRules, boundPolicy, defaultPolicy,
	)

	strategy := RouteStrategyPriority
	var (
		hitRuleCode   string
		hitRuleName   string
		hitPolicyCode string
		hitPolicyName string
	)
	if hitPolicy != nil {
		hitPolicyCode = hitPolicy.PolicyCode
		hitPolicyName = hitPolicy.PolicyName
	}

	step4Rows := make([]RouteTraceCandidate, 0, len(items))
	if matchedRule != nil {
		hitRuleCode = matchedRule.RuleCode
		hitRuleName = nonEmptyStr(matchedRule.RuleName, matchedRule.RuleCode)
		if matchedRule.Strategy >= RouteStrategyPriority && matchedRule.Strategy <= RouteStrategyBalanceFirst {
			strategy = matchedRule.Strategy
		}
		ruleFailover := defaultAutoFailover && matchedRule.EnableFailover

		filteredItems := make([]scoredCandidate, 0, len(items))
		for i := range items {
			it := items[i]
			tc := RouteTraceCandidate{
				ProductID:   it.productID,
				ProductCode: it.cand.ProductCode,
				ProductName: it.cand.ProductName,
				ChannelCode: it.cand.ChannelCode,
				AccountCode: it.cand.AccountCode,
			}

			// 规则级独立熔断成功率检查
			if matchedRule.CustomCbRate.IsPositive() && it.sampleCount > 0 && it.successRate.LessThan(matchedRule.CustomCbRate) {
				tc.Passed = false
				tc.Reason = fmt.Sprintf(
					"成功率 %s%% 低于规则独立熔断阈值 %s%%",
					it.successRate.Mul(decimal.NewFromInt(100)).StringFixed(1),
					matchedRule.CustomCbRate.Mul(decimal.NewFromInt(100)).StringFixed(1),
				)
				step4Rows = append(step4Rows, tc)
				continue
			}

			// 当规则指定了候选目标池时，检查候选是否命中规则目标池并继承权重/顺序
			var matchedTarget *RouteRuleTargetSpec
			if len(matchedRule.Targets) > 0 {
				for idx := range matchedRule.Targets {
					t := &matchedRule.Targets[idx]
					if targetMatches(*t, it.productID, it.accountID, it.cand.ChannelCode) {
						matchedTarget = t
						break
					}
				}
				if matchedTarget == nil {
					tc.Passed = false
					tc.Reason = fmt.Sprintf("不在命中规则「%s」候选通道池内", hitRuleName)
					step4Rows = append(step4Rows, tc)
					continue
				}
				it.ruleMatched = true
				it.cand.MatchedRuleCode = matchedRule.RuleCode
				it.cand.SortOrder = matchedTarget.Sort
				if matchedTarget.Weight > 0 && !it.policyApplied {
					it.cand.EffectiveWeight = matchedTarget.Weight
				}
			}

			it.cand.MatchedPolicyCode = hitPolicyCode
			it.cand.MatchedPolicyName = hitPolicyName
			it.cand.DispatchStrategy = strategy
			if !it.locked && !it.policyApplied {
				it.cand.AllowFailover = ruleFailover
				if !ruleFailover {
					it.cand.MaxFailoverRetries = 0
				} else {
					it.cand.MaxFailoverRetries = maxFailoverRetries
				}
			}

			tc.Passed = true
			tc.Reason = fmt.Sprintf("命中规则目标池（权重 %d · 顺序 %d）", it.cand.EffectiveWeight, it.cand.SortOrder)
			step4Rows = append(step4Rows, tc)
			filteredItems = append(filteredItems, it)
		}
		items = filteredItems
	} else {
		for i := range items {
			items[i].cand.MatchedPolicyCode = hitPolicyCode
			items[i].cand.MatchedPolicyName = hitPolicyName
			items[i].cand.DispatchStrategy = strategy
			step4Rows = append(step4Rows, RouteTraceCandidate{
				ProductID:   items[i].productID,
				ProductCode: items[i].cand.ProductCode,
				ProductName: items[i].cand.ProductName,
				ChannelCode: items[i].cand.ChannelCode,
				AccountCode: items[i].cand.AccountCode,
				Passed:      true,
				Reason:      "未指定专属规则，按产品优先级与默认权重兜底",
			})
		}
	}

	// 定时降权与熔断降权具有最高权重约束效力
	for i := range items {
		if items[i].forcedWeight != nil {
			items[i].cand.EffectiveWeight = *items[i].forcedWeight
		}
	}

	// Step 5: 执行 8 种调度切换算法排序
	if len(items) > 0 {
		// 先排确定性基线顺序
		sort.SliceStable(items, func(i, j int) bool {
			if in.BizType == 2 && items[i].drainPriority != items[j].drainPriority {
				return items[i].drainPriority
			}
			if items[i].ruleMatched != items[j].ruleMatched {
				return items[i].ruleMatched
			}
			switch strategy {
			case RouteStrategyPriority:
				if items[i].cand.SortOrder != items[j].cand.SortOrder {
					return items[i].cand.SortOrder < items[j].cand.SortOrder
				}
			case RouteStrategyWeighted:
				if items[i].cand.EffectiveWeight != items[j].cand.EffectiveWeight {
					return items[i].cand.EffectiveWeight > items[j].cand.EffectiveWeight
				}
			case RouteStrategyLowestCost:
				if !items[i].estimatedFee.Equal(items[j].estimatedFee) {
					return items[i].estimatedFee.LessThan(items[j].estimatedFee)
				}
			case RouteStrategySuccessRate:
				if !items[i].successRate.Equal(items[j].successRate) {
					return items[i].successRate.GreaterThan(items[j].successRate)
				}
			case RouteStrategyLowestLatency:
				li, lj := items[i].avgLatencyMs, items[j].avgLatencyMs
				// 无延迟采样的候选视为长尾（置后，保证有真实低延迟观测的通道优先）
				if li <= 0 {
					li = 1 << 60
				}
				if lj <= 0 {
					lj = 1 << 60
				}
				if li != lj {
					return li < lj
				}
			case RouteStrategyConsecFailSwitch:
				thresh := int64(3)
				if matchedRule != nil && matchedRule.ConsecSwitchCnt > 0 {
					thresh = matchedRule.ConsecSwitchCnt
				}
				iDegraded := items[i].consecFails >= thresh
				jDegraded := items[j].consecFails >= thresh
				if iDegraded != jDegraded {
					return !iDegraded
				}
				if items[i].consecFails != items[j].consecFails {
					return items[i].consecFails < items[j].consecFails
				}
			case RouteStrategyBalanceFirst:
				if items[i].hasBalance != items[j].hasBalance {
					return items[i].hasBalance
				}
				if items[i].hasBalance && !items[i].availBalance.Equal(items[j].availBalance) {
					return items[i].availBalance.GreaterThan(items[j].availBalance)
				}
			}

			if items[i].cand.SortOrder != items[j].cand.SortOrder {
				return items[i].cand.SortOrder < items[j].cand.SortOrder
			}
			if items[i].cand.ProductPriority != items[j].cand.ProductPriority {
				return items[i].cand.ProductPriority < items[j].cand.ProductPriority
			}
			if items[i].cand.EffectiveWeight != items[j].cand.EffectiveWeight {
				return items[i].cand.EffectiveWeight > items[j].cand.EffectiveWeight
			}
			if items[i].cand.ProductCode != items[j].cand.ProductCode {
				return items[i].cand.ProductCode < items[j].cand.ProductCode
			}
			return items[i].cand.AccountCode < items[j].cand.AccountCode
		})

		stateKey := buildDispatchStateKey(in.BizType, currency, method, hitRuleCode)
		if strategy == RouteStrategyWeighted && len(items) > 1 {
			// 代付高水位优先消水队列不参与随机/加权打乱，保持其绝对优先地位
			startOffset := 0
			if in.BizType == 2 {
				for startOffset < len(items) && items[startOffset].drainPriority {
					startOffset++
				}
			}
			if len(items)-startOffset > 1 {
				wItems := make([]WeightedItem, 0, len(items)-startOffset)
				for idx := startOffset; idx < len(items); idx++ {
					wItems = append(wItems, WeightedItem{
						ProductID: items[idx].productID,
						Weight:    items[idx].cand.EffectiveWeight,
					})
				}
				winRel := state.PickSWRR(stateKey+":swrr", wItems, dryRun)
				winAbs := startOffset + winRel
				if winAbs > startOffset && winAbs < len(items) {
					winner := items[winAbs]
					copy(items[startOffset+1:winAbs+1], items[startOffset:winAbs])
					items[startOffset] = winner
				}
			}
		} else if strategy == RouteStrategyRoundRobin && len(items) > 1 {
			startOffset := 0
			if in.BizType == 2 {
				for startOffset < len(items) && items[startOffset].drainPriority {
					startOffset++
				}
			}
			subLen := len(items) - startOffset
			if subLen > 1 {
				rot := state.NextRoundRobin(stateKey+":rr", subLen, dryRun)
				if rot > 0 {
					rotated := make([]scoredCandidate, subLen)
					for k := 0; k < subLen; k++ {
						rotated[k] = items[startOffset+(rot+k)%subLen]
					}
					copy(items[startOffset:], rotated)
				}
			}
		}
	}

	selected := make([]SelectedCandidate, 0, len(items))
	step5Rows := make([]RouteTraceCandidate, 0, len(items))
	for idx, it := range items {
		selected = append(selected, it.cand)
		role := fmt.Sprintf("第 %d 顺位（主通道）", idx+1)
		if idx > 0 {
			role = fmt.Sprintf("第 %d 顺位（备选通道）", idx+1)
		}
		step5Rows = append(step5Rows, RouteTraceCandidate{
			ProductID:   it.productID,
			ProductCode: it.cand.ProductCode,
			ProductName: it.cand.ProductName,
			ChannelCode: it.cand.ChannelCode,
			AccountCode: it.cand.AccountCode,
			Passed:      true,
			Reason:      role,
			Detail:      fmt.Sprintf("策略 %s | 权重 %d", DispatchStrategyLabel(strategy), it.cand.EffectiveWeight),
		})
	}

	traceSteps := []RouteTraceStep{
		{
			Step:       1,
			Title:      "基础能力与资质初筛",
			Summary:    fmt.Sprintf("从 %d 个通道产品中筛选出 %d 个符合启用状态/国家/币种/方式的产品", len(pool), len(baseEligible)),
			Candidates: step1Rows,
		},
		{
			Step:       2,
			Title:      "准入安检过滤（熔断 / 限额 / 时段 / 余额）",
			Summary:    fmt.Sprintf("按模板准入开关过滤后保留 %d 个健康可用产品", len(eligible)),
			Candidates: step2Rows,
		},
		{
			Step:       3,
			Title:      "商户 / 分组 / 代理黑白名单与锁定校验",
			Summary:    fmt.Sprintf("按策略层级 %s 裁决后保留 %d 个合规产品", winningScope, len(items)),
			Candidates: step3Rows,
		},
		{
			Step:       4,
			Title:      fmt.Sprintf("路由规则匹配（来源：%s）", HitSourceLabel(hitSource)),
			Summary:    buildStep4Summary(hitSource, hitPolicyName, hitRuleName, strategy),
			Candidates: step4Rows,
		},
		{
			Step:       5,
			Title:      fmt.Sprintf("调度排序与终选输出（%s）", DispatchStrategyLabel(strategy)),
			Summary:    fmt.Sprintf("共输出 %d 条有序候选（主通道 1 + 容灾备选 %d，最多切备 %d 次）", len(selected), maxInt(0, len(selected)-1), maxFailoverRetries),
			Candidates: step5Rows,
		},
	}

	return RouteSimulationResult{
		HitSource:        hitSource,
		HitPolicyCode:    hitPolicyCode,
		HitPolicyName:    hitPolicyName,
		HitRuleCode:      hitRuleCode,
		HitRuleName:      hitRuleName,
		DispatchStrategy: strategy,
		AutoFailover:     defaultAutoFailover,
		MaxFailoverRetry: maxFailoverRetries,
		Candidates:       selected,
		TraceSteps:       traceSteps,
	}
}

func resolveActiveRoutePolicies(
	bizType int32,
	currency string,
	groupIDs []uint64,
	policies []RoutePolicySpec,
	bindings []RoutePolicyBindingSpec,
) (bound *RoutePolicySpec, def *RoutePolicySpec) {
	policyByID := make(map[int64]*RoutePolicySpec, len(policies))
	for i := range policies {
		p := &policies[i]
		if p.Status != 1 || p.BizType != int64(bizType) {
			continue
		}
		if currency != "" && !strings.EqualFold(p.Currency, currency) {
			continue
		}
		policyByID[p.PolicyID] = p
		if p.IsDefault && def == nil {
			def = p
		}
	}

	if len(groupIDs) > 0 && len(bindings) > 0 {
		groupSet := make(map[int64]struct{}, len(groupIDs))
		for _, gid := range groupIDs {
			if gid > 0 {
				groupSet[int64(gid)] = struct{}{}
			}
		}
		var bestBinding *RoutePolicyBindingSpec
		for i := range bindings {
			b := &bindings[i]
			if b.Status != 1 || b.BizType != int64(bizType) {
				continue
			}
			if currency != "" && !strings.EqualFold(b.Currency, currency) {
				continue
			}
			if _, ok := groupSet[b.GroupID]; !ok {
				continue
			}
			if _, ok := policyByID[b.PolicyID]; !ok {
				continue
			}
			if bestBinding == nil || b.Priority < bestBinding.Priority || (b.Priority == bestBinding.Priority && b.BindingID < bestBinding.BindingID) {
				bestBinding = b
			}
		}
		if bestBinding != nil {
			bound = policyByID[bestBinding.PolicyID]
		}
	}
	return bound, def
}

func resolveWinningRule(
	in RouteInput,
	method, country, currency, cardBIN string,
	standaloneRules []RouteRuleSpec,
	boundPolicy, defaultPolicy *RoutePolicySpec,
) (hitSource string, hitPolicy *RoutePolicySpec, matchedRule *RouteRuleSpec) {
	// ① 应用级专属路由（TargetType=4） > 商户专属路由（TargetType=3） > 商户组专属路由（TargetType=2）
	var appOnly []RouteRuleSpec
	var merchantOnly []RouteRuleSpec
	var groupOnly []RouteRuleSpec
	var legacyGlobal []RouteRuleSpec
	for _, r := range standaloneRules {
		if r.PolicyID > 0 {
			continue
		}
		switch r.TargetType {
		case 4:
			appOnly = append(appOnly, r)
		case 3:
			merchantOnly = append(merchantOnly, r)
		case 2:
			groupOnly = append(groupOnly, r)
		case 1:
			legacyGlobal = append(legacyGlobal, r)
		}
	}

	if r := findBestRule(in, method, country, currency, cardBIN, appOnly); r != nil {
		return "APP_RULE", nil, r
	}
	if r := findBestRule(in, method, country, currency, cardBIN, merchantOnly); r != nil {
		return "MERCHANT_RULE", nil, r
	}
	// ② 商户组专属产品路由（TargetType=2）
	if r := findBestRule(in, method, country, currency, cardBIN, groupOnly); r != nil {
		return "GROUP_RULE", nil, r
	}
	// ③ 商户组绑定的路由策略模板（按业务方向 + 币种）
	if boundPolicy != nil {
		if r := findBestPolicyRule(method, country, currency, in.MCC, cardBIN, in.Amount, boundPolicy.Rules); r != nil {
			return "GROUP_POLICY", boundPolicy, r
		}
	}
	// ④ 币种默认兜底策略模板
	if defaultPolicy != nil {
		if r := findBestPolicyRule(method, country, currency, in.MCC, cardBIN, in.Amount, defaultPolicy.Rules); r != nil {
			return "DEFAULT_POLICY", defaultPolicy, r
		}
	}
	// 兼容未迁移到模板的独立全局规则
	if r := findBestRule(in, method, country, currency, cardBIN, legacyGlobal); r != nil {
		return "GLOBAL_RULE", nil, r
	}
	// ⑤ 产品默认优先级与权重兜底
	if boundPolicy != nil {
		return "PRODUCT_DEFAULT", boundPolicy, nil
	}
	return "PRODUCT_DEFAULT", defaultPolicy, nil
}

func findBestPolicyRule(method, country, currency, mcc, cardBIN string, amount decimal.Decimal, rules []RouteRuleSpec) *RouteRuleSpec {
	var best *RouteRuleSpec
	bestScore := -1
	inMCC := strings.TrimSpace(mcc)
	for i := range rules {
		r := &rules[i]
		if r.MethodCode != "" && method != "" && !strings.EqualFold(r.MethodCode, method) {
			continue
		}
		if r.CountryCode != "" && country != "" && !strings.EqualFold(r.CountryCode, country) {
			continue
		}
		if r.Currency != "" && currency != "" && !strings.EqualFold(r.Currency, currency) {
			continue
		}
		if r.MCC != "" && !strings.EqualFold(strings.TrimSpace(r.MCC), inMCC) {
			continue
		}
		if r.CardBINPrefix != "" && !strings.HasPrefix(cardBIN, strings.TrimSpace(r.CardBINPrefix)) {
			continue
		}
		if !amountInRange(amount, r.MinAmount, r.MaxAmount, "") {
			continue
		}
		// 越具体的条件（如填了金额分段、具体支付方式、MCC、卡 BIN）特异性分越高
		score := 0
		if r.MethodCode != "" {
			score += 10
		}
		if r.MinAmount.IsPositive() || r.MaxAmount.IsPositive() {
			score += 5
		}
		if r.CountryCode != "" {
			score += 3
		}
		if r.MCC != "" {
			score += 2
		}
		if r.CardBINPrefix != "" {
			score += 2
		}
		if best == nil || score > bestScore || (score == bestScore && r.Priority < best.Priority) {
			best = r
			bestScore = score
		}
	}
	return best
}

func isExcludedCandidate(c ProductCandidate, excluded map[string]struct{}) bool {
	if _, skip := excluded[strings.ToUpper(c.ChannelCode)]; skip {
		return true
	}
	if _, skip := excluded[strings.ToUpper(c.AccountCode)]; skip {
		return true
	}
	if c.ProductCode != "" {
		if _, skip := excluded[strings.ToUpper(c.ProductCode)]; skip {
			return true
		}
	}
	return false
}

func buildDispatchStateKey(bizType int32, currency, method, ruleCode string) string {
	return fmt.Sprintf("%d:%s:%s:%s", bizType, strings.ToUpper(currency), strings.ToUpper(method), ruleCode)
}

func nonEmptyStr(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return val
	}
	return fallback
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// DispatchStrategyLabel 返回 8 种调度策略对应的中文名称。
func DispatchStrategyLabel(strategy int64) string {
	switch strategy {
	case RouteStrategyPriority:
		return "主备顺序容灾"
	case RouteStrategyWeighted:
		return "加权分流"
	case RouteStrategyLowestCost:
		return "成本最低优先"
	case RouteStrategySuccessRate:
		return "成功率优先"
	case RouteStrategyRoundRobin:
		return "顺序轮询"
	case RouteStrategyLowestLatency:
		return "延迟最低优先"
	case RouteStrategyConsecFailSwitch:
		return "连续失败切换"
	case RouteStrategyBalanceFirst:
		return "通道余额优先"
	default:
		return "主备顺序容灾"
	}
}

// HitSourceLabel 返回命中策略来源的中文展示文本。
func HitSourceLabel(src string) string {
	switch src {
	case "MERCHANT_RULE":
		return "① 商户专属产品路由"
	case "GROUP_RULE":
		return "② 商户组专属产品路由"
	case "GROUP_POLICY":
		return "③ 商户组绑定策略模板"
	case "DEFAULT_POLICY":
		return "③ 币种默认兜底策略模板"
	case "GLOBAL_RULE":
		return "③ 全局路由规则"
	default:
		return "④ 产品默认优先级与权重兜底"
	}
}

func buildStep4Summary(hitSource, policyName, ruleName string, strategy int64) string {
	src := HitSourceLabel(hitSource)
	if policyName != "" && ruleName != "" {
		return fmt.Sprintf("%s · 模板「%s」· 规则「%s」（%s）", src, policyName, ruleName, DispatchStrategyLabel(strategy))
	}
	if ruleName != "" {
		return fmt.Sprintf("%s · 规则「%s」（%s）", src, ruleName, DispatchStrategyLabel(strategy))
	}
	return src
}

func resolveForcedWeight(
	base *int64,
	useSchedule bool,
	scheduleWeight *int64,
	useCircuit bool,
	circuitWeight *int64,
) *int64 {
	var best *int64
	consider := func(ptr *int64) {
		if ptr == nil {
			return
		}
		v := *ptr
		if best == nil || v < *best {
			best = &v
		}
	}
	consider(base)
	if useSchedule {
		consider(scheduleWeight)
	}
	if useCircuit {
		consider(circuitWeight)
	}
	return best
}
