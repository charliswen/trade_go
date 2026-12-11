// Package router 提供渠道域纯内存、零外部 I/O、零 float64 的核心选路算法：
// 1. 通道支持的国家与币种列表归一化与精确匹配（含 "*" 全局通配符）；
// 2. 同通道同方式多限额档位产品筛选与优先级排序；
// 3. 多主体（商户 > 商户组 > 直属代理 > 上级代理链 > 全局默认）按「业务类型 + 支付方式 + 币种」维度的分级继承与覆盖。
package router

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"

	"trade_go/pkg/conv"
	"trade_go/pkg/payutil"
)

// 策略绑定主体类型常量（与 t_merchant_channel_policy.target_type 严格对齐）。
const (
	PolicyTargetMerchant int64 = 1 // 指定商户
	PolicyTargetGroup    int64 = 2 // 商户分组
	PolicyTargetAgent    int64 = 3 // 代理商（支持多级代理链由近及远继承）
)

// 路由命中的生效策略作用域标识（便于路由排错与监控观测）。
const (
	PolicyScopeMerchant = "MERCHANT"
	PolicyScopeGroup    = "GROUP"
	PolicyScopeAgent    = "AGENT"
	PolicyScopeGlobal   = "GLOBAL"
)

// ParseAgentChain 将 t_merchant.agent_id 与 t_merchant.agent_ids（如 ",1,5,12,"）解析为
// 「从直属代理到顶层代理（由近及远）」去重后的代理 ID 切片（如 [12, 5, 1]）。
func ParseAgentChain(directAgentID uint64, agentIDsCSV string) []uint64 {
	seen := make(map[uint64]struct{}, 4)
	out := make([]uint64, 0, 4)
	appendID := func(id uint64) {
		if id == 0 {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	appendID(directAgentID)
	// t_merchant.agent_ids 按根代理->直属代理升序存放，逆序遍历以保证最近的上级代理优先
	parts := strings.Split(agentIDsCSV, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		tok := strings.TrimSpace(parts[i])
		if tok == "" {
			continue
		}
		if id, err := strconv.ParseUint(tok, 10, 64); err == nil {
			appendID(id)
		}
	}
	return out
}

// NormalizeCountryList 将国家码列表归一化为去重、大写的 ISO 3166-1 alpha-2 逗号串与切片；
// 若包含 "*" 则归一化为单一通配符 "*"，表示全球不限。
func NormalizeCountryList(items []string) (string, []string, error) {
	if len(items) == 0 {
		return "", nil, nil
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		for _, tok := range conv.CSVToSlice(raw) {
			if tok == "*" {
				return "*", []string{"*"}, nil
			}
			norm := payutil.NormalizeCountryCode(tok)
			if norm == "" {
				return "", nil, fmt.Errorf("router: invalid ISO country code %q", tok)
			}
			if _, dup := seen[norm]; dup {
				continue
			}
			seen[norm] = struct{}{}
			out = append(out, norm)
		}
	}
	return conv.SliceToCSV(out), out, nil
}

// NormalizeCurrencyList 将币种码列表归一化为去重、大写的 ISO 4217 逗号串与切片；
// 若包含 "*" 则归一化为单一通配符 "*"，表示币种不限。
func NormalizeCurrencyList(items []string) (string, []string, error) {
	if len(items) == 0 {
		return "", nil, nil
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		for _, tok := range conv.CSVToSlice(raw) {
			if tok == "*" {
				return "*", []string{"*"}, nil
			}
			norm := payutil.NormalizeCurrencyCode(tok)
			if norm == "" {
				return "", nil, fmt.Errorf("router: invalid ISO currency code %q", tok)
			}
			if _, dup := seen[norm]; dup {
				continue
			}
			seen[norm] = struct{}{}
			out = append(out, norm)
		}
	}
	return conv.SliceToCSV(out), out, nil
}

// MatchesScopeCSV 判断逗号分隔的范围配置（国家或币种）是否支持目标编码；
// 空串或 "*" 视为全局通配放行，否则要求精确整词匹配（避免 "US" 误匹配 "AUS"）。
func MatchesScopeCSV(scopeCSV, target string) bool {
	t := strings.ToUpper(strings.TrimSpace(target))
	if t == "" {
		return true
	}
	s := strings.TrimSpace(scopeCSV)
	if s == "" || s == "*" {
		return true
	}
	for _, item := range conv.CSVToSlice(s) {
		up := strings.ToUpper(item)
		if up == "*" || up == t {
			return true
		}
	}
	return false
}

// RouteInput 描述一次路由选路请求的交易上下文（含商户组、代理链、应用 ID 与行业 MCC）。
type RouteInput struct {
	BizType         int32
	MerchantID      uint64
	AppID           uint64   // 商户应用 ID（用于 TargetType=4 应用级路由规则匹配）
	GroupIDs        []uint64 // 商户所属商户组 ID 列表
	AgentChain      []uint64 // 上级代理链（按从直属代理到顶层代理顺序排列）
	MethodCode      string
	CountryCode     string
	Currency        string
	MCC             string // 商户行业 MCC（用于按行业分流规则匹配）
	Amount          decimal.Decimal
	CardBIN         string
	ExcludeChannels []string
}

// 路由规则调度策略常量（与 t_route_rule.strategy 严格对齐）。
const (
	RouteStrategyPriority         int64 = 1 // 主备顺序容灾（Sort ASC -> Priority ASC -> Weight DESC）
	RouteStrategyWeighted         int64 = 2 // 加权分流（SWRR 平滑加权轮询）
	RouteStrategyLowestCost       int64 = 3 // 成本最低优先（EstimatedFee ASC -> Sort ASC）
	RouteStrategySuccessRate      int64 = 4 // 成功率优先（SuccessRate DESC -> Sort ASC）
	RouteStrategyRoundRobin       int64 = 5 // 顺序轮询（均匀轮流调度）
	RouteStrategyLowestLatency    int64 = 6 // 延迟最低优先（AvgLatencyMs ASC -> Sort ASC）
	RouteStrategyConsecFailSwitch int64 = 7 // 连续失败切换（连败达阈值自动切备通道）
	RouteStrategyBalanceFirst     int64 = 8 // 通道余额优先（代付专用：优先高可用余额）
)

// ProductCandidate 描述一个已启用且待评估的“通道 + MID 账号 + 产品档位”候选单元。
type ProductCandidate struct {
	ChannelID                int64
	ProductID                int64
	ProductCode              string
	ProductName              string
	ProductPriority          int64 // 同方式多产品优先顺序（越小越优先，默认 100）
	AccountID                int64
	ChannelCode              string
	AccountCode              string
	AdapterCode              string
	CallbackDomain           string
	ReturnDomain             string
	CheckoutDomain           string
	SupportPartialAutoRefund bool
	SupportedCountriesCSV    string
	SupportedCurrenciesCSV   string
	MethodCode               string
	CountryCode              string
	Currency                 string
	MinAmount                decimal.Decimal
	MaxAmount                decimal.Decimal
	FixedAmountsCSV          string
	DefaultWeight            int64
	ForcedWeight             *int64          // 非 nil 时由维护/熔断降权强制覆写权重（高于规则与策略权重）
	ScheduleDegradeWeight    *int64          // 非 nil 时表示定时切量窗口降权值（由 skip_off_hours 开关控制是否生效）
	CircuitDegradeWeight     *int64          // 非 nil 时表示熔断/半开降权值（由 skip_open_cb 开关控制是否生效）
	EstimatedFee             decimal.Decimal // 预估通道单笔成本（仅策略 3 成本优先使用）
	SuccessRate              decimal.Decimal // 近期成功率 0~1（策略 4 及规则级独立熔断使用，零采样视为 1）
	SampleCount              int64           // 滑动窗口近期样本笔数
	AvgLatencyMs             int64           // 近期平均上游响应耗时 ms（策略 6 延迟最低优先使用）
	ConsecFails              int64           // 当前连续失败笔数（策略 7 连续失败切换使用）
	AvailableBalance         decimal.Decimal // 上游可用余额（策略 8 通道余额优先使用）
	HasBalance               bool            // 是否存在有效的实时余额快照
	CircuitOpen              bool            // 是否处于熔断 OPEN 或半开配额耗尽状态
	CircuitReason            string          // 熔断拦截原因
	LimitExceeded            bool            // 是否已超账号日/月限额或产品日限额
	LimitReason              string          // 限额超限原因
	OffHoursBlocked          bool            // 是否处于定时维护停用窗口或非营业时段
	OffHoursReason           string          // 营业时间/维护窗口拦截原因
	LowBalanceBlocked        bool            // 代付水位或余额是否不足以覆盖本笔出款
	LowBalanceReason         string          // 余额不足拦截原因
	ScopeBlocked             bool            // 是否超出通道 ∩ 适配器 ∩ 支付方式三方能力交集
	ScopeReason              string          // 三方能力交集拦截原因
	DrainPriority            bool            // 代付命中余额高水位/强消水时为 true，优先调度以压低上游沉淀资金
	ChannelEnabled           bool
	AccountEnabled           bool
	ProductEnabled           bool
}

// MerchantPolicy 描述绑定在指定主体（商户/商户组/代理）上的通道/产品策略：
// 1:指定白名单池 2:黑名单禁止 3:权重覆盖 4:锁定禁止切换。
type MerchantPolicy struct {
	TargetType       int64  // 1:商户; 2:商户分组; 3:代理商（<=0 默认按商户 1 兼容）
	TargetID         uint64 // 主体 ID
	ChannelProductID int64  // >0 表示精确绑定到指定产品档位；0 表示按 ChannelCode/ChannelAccountID 生效
	ChannelCode      string
	ChannelAccountID int64 // 0 表示匹配该通道下全部 MID
	MethodCode       string
	Currency         string
	PolicyType       int64
	AllowFailover    bool
	WeightOverride   int64 // <0 表示不覆盖
}

// RouteRuleTargetSpec 描述单条路由规则下的单个候选目标权重与排序。
type RouteRuleTargetSpec struct {
	ProductID   int64
	AccountID   int64
	ChannelCode string
	Weight      int64
	Sort        int64
}

// RouteRuleSpec 描述单条启用中的路由规则及其目标池。
type RouteRuleSpec struct {
	RuleID          int64
	RuleCode        string
	RuleName        string
	PolicyID        int64 // >0 表示隶属于策略模板 t_route_policy.id；0 表示独立规则/商户组专属路由
	TargetType      int64 // 1:全局 2:分组 3:商户 4:应用
	TargetID        int64
	MethodCode      string
	CountryCode     string
	Currency        string
	MCC             string // 行业 MCC 匹配（空表示不限）
	CardBINPrefix   string
	MinAmount       decimal.Decimal
	MaxAmount       decimal.Decimal
	Strategy        int64           // 1:主备顺序容灾 2:加权分流 3:成本最低 4:成功率优先 5:顺序轮询 6:延迟最低 7:连续失败切换 8:通道余额优先
	EnableFailover  bool
	CustomCbRate    decimal.Decimal // 规则级独立熔断成功率下限(0~1，0 表示走全局默认)
	ConsecSwitchCnt int64           // 连续失败切换阈值笔数(Strategy=7 生效)
	Priority        int64
	Targets         []RouteRuleTargetSpec
}

// SelectedCandidate 表示通过全部规则过滤并排序后的最终路由候选通道产品。
type SelectedCandidate struct {
	ProductID                int64
	ProductCode              string
	ProductName              string
	AccountID                int64
	ChannelCode              string
	AccountCode              string
	AdapterCode              string
	CallbackDomain           string
	ReturnDomain             string
	CheckoutDomain           string
	SupportPartialAutoRefund bool
	AllowFailover            bool
	MaxFailoverRetries       int32  // 最多自动切备次数（<=0 表示不限制或按候选池长度）
	EffectiveWeight          int64
	SortOrder                int64
	ProductPriority          int64
	MatchedRuleCode          string
	MatchedPolicyCode        string
	MatchedPolicyName        string
	DispatchStrategy         int64
	PolicyScope              string // MERCHANT / GROUP / AGENT / GLOBAL
	DrainPriority            bool   // 代付是否命中高水位优先消水调度
}

// EvaluateRoute 执行确定性纯内存智能路由筛选与排序：
//  1. 过滤停用通道/账号/产品、国家与币种范围、支付方式、单笔限额、固定面额及排除通道/产品；
//  2. 按「商户 > 商户组 > 直属代理 > 上级代理链 > 全局默认」在当前 (业务类型+支付方式+币种) 维度做分级继承与覆盖；
//     黑名单(2)沿整条作用域链叠加生效；首个命中指定池(1)/锁定(4)的层级即成为唯一允许通道池，不再回落低优先级；
//  3. 匹配最高优先级路由规则并按（命中规则 > 规则排序 ASC > 产品优先级 ASC > 权重 DESC > 产品编码 ASC）输出候选列表。
func EvaluateRoute(
	in RouteInput,
	pool []ProductCandidate,
	policies []MerchantPolicy,
	rules []RouteRuleSpec,
) []SelectedCandidate {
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

	// 1. 基础资质、国家/币种范围、支付方式、单笔限额/固定面额与排除列表过滤
	eligible := make([]ProductCandidate, 0, len(pool))
	for _, c := range pool {
		if !c.ChannelEnabled || !c.AccountEnabled || !c.ProductEnabled {
			continue
		}
		if _, skip := excluded[strings.ToUpper(c.ChannelCode)]; skip {
			continue
		}
		if _, skip := excluded[strings.ToUpper(c.AccountCode)]; skip {
			continue
		}
		if c.ProductCode != "" {
			if _, skip := excluded[strings.ToUpper(c.ProductCode)]; skip {
				continue
			}
		}
		if !MatchesScopeCSV(c.SupportedCountriesCSV, country) || !MatchesScopeCSV(c.SupportedCurrenciesCSV, currency) {
			continue
		}
		if c.CountryCode != "" && country != "" && !strings.EqualFold(c.CountryCode, country) {
			continue
		}
		if c.Currency != "" && currency != "" && !strings.EqualFold(c.Currency, currency) {
			continue
		}
		if method != "" && c.MethodCode != "" && !strings.EqualFold(c.MethodCode, method) {
			continue
		}
		if !amountInRange(in.Amount, c.MinAmount, c.MaxAmount, c.FixedAmountsCSV) {
			continue
		}
		eligible = append(eligible, c)
	}
	if len(eligible) == 0 {
		return nil
	}

	// 2. 构建分级策略层级（商户 > 商户组 > 直属代理 > 上级代理链），按当前 (method, currency) 独立裁决
	applicable := make([]MerchantPolicy, 0, len(policies))
	for _, p := range policies {
		if p.MethodCode != "" && method != "" && !strings.EqualFold(p.MethodCode, method) {
			continue
		}
		if p.Currency != "" && currency != "" && !strings.EqualFold(p.Currency, currency) {
			continue
		}
		// 兼容旧调用方未填 TargetType/TargetID 时默认归属当前商户
		if p.TargetType <= 0 {
			p.TargetType = PolicyTargetMerchant
			if p.TargetID == 0 {
				p.TargetID = in.MerchantID
			}
		}
		applicable = append(applicable, p)
	}

	tiers := buildPolicyTiers(in, applicable)

	// 黑名单沿全部作用域链叠加生效；指定白名单(1)/锁定(4)取首个命中的最高优先级层级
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

	type scored struct {
		cand          SelectedCandidate
		productID     int64
		accountID     int64
		forcedWeight  *int64
		estimatedFee  decimal.Decimal
		successRate   decimal.Decimal
		drainPriority bool
		locked        bool
		ruleMatched   bool
		policyApplied bool
	}

	items := make([]scored, 0, len(eligible))
	for _, c := range eligible {
		// 任意层级的黑名单命中即一票否决
		blacklisted := false
		for _, bl := range blacklists {
			if policyMatchesCandidate(bl, c) {
				blacklisted = true
				break
			}
		}
		if blacklisted {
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
		allowFailover := in.BizType == 1 // 默认仅代收允许自动级联切通道，代付保守关闭
		policySetFailover := false
		lockedMatch := false
		whitelistMatch := false

		// 仅在胜出层级的指定/锁定策略中评估准入（若存在胜出层级但未命中，则严禁外泄至其他未指定通道）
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
			continue
		}
		if !hasLocked && hasWhitelist && !whitelistMatch {
			continue
		}

		// 权重覆盖策略（按层级由高到低首个命中生效）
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
		if !succRate.IsPositive() {
			succRate = decimal.NewFromInt(1)
		}
		items = append(items, scored{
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
				EffectiveWeight:          weight,
				SortOrder:                1000,
				ProductPriority:          prodPrio,
				PolicyScope:              winningScope,
				DrainPriority:            c.DrainPriority,
			},
			productID:     c.ProductID,
			accountID:     c.AccountID,
			forcedWeight:  c.ForcedWeight,
			estimatedFee:  c.EstimatedFee,
			successRate:   succRate,
			drainPriority: c.DrainPriority,
			locked:        lockedMatch,
			policyApplied: policySetFailover,
		})
	}
	if len(items) == 0 {
		return nil
	}

	// 3. 查找最精准匹配的路由规则（按生效维度特异性降序、priority 升序）
	strategy := RouteStrategyPriority
	matchedRule := findBestRule(in, method, country, currency, cardBIN, rules)
	if matchedRule != nil {
		if matchedRule.Strategy >= RouteStrategyPriority && matchedRule.Strategy <= RouteStrategySuccessRate {
			strategy = matchedRule.Strategy
		}
		if len(matchedRule.Targets) > 0 {
			for i := range items {
				for _, t := range matchedRule.Targets {
					if targetMatches(t, items[i].productID, items[i].accountID, items[i].cand.ChannelCode) {
						items[i].ruleMatched = true
						items[i].cand.MatchedRuleCode = matchedRule.RuleCode
						items[i].cand.SortOrder = t.Sort
						if t.Weight > 0 && !items[i].policyApplied {
							items[i].cand.EffectiveWeight = t.Weight
						}
						if !items[i].locked && !items[i].policyApplied {
							items[i].cand.AllowFailover = matchedRule.EnableFailover
						}
						break
					}
				}
			}
		}
	}

	// 定时降权/熔断降权具有最高权重约束效力
	for i := range items {
		if items[i].forcedWeight != nil {
			items[i].cand.EffectiveWeight = *items[i].forcedWeight
		}
	}

	// 4. 按命中路由规则策略稳定排序（全链路零 float64；代付高水位消水候选优先）
	sort.SliceStable(items, func(i, j int) bool {
		if in.BizType == 2 && items[i].drainPriority != items[j].drainPriority {
			return items[i].drainPriority
		}
		if items[i].ruleMatched != items[j].ruleMatched {
			return items[i].ruleMatched
		}
		switch strategy {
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

	out := make([]SelectedCandidate, 0, len(items))
	for _, it := range items {
		out = append(out, it.cand)
	}
	return out
}

type policyTier struct {
	name     string
	policies []MerchantPolicy
}

// buildPolicyTiers 按「商户 > 商户组 > 直属代理 > 上级代理链（由近及远）」组织策略层级。
func buildPolicyTiers(in RouteInput, applicable []MerchantPolicy) []policyTier {
	tiers := make([]policyTier, 0, 2+len(in.AgentChain))

	// Tier 0: 商户自身
	if in.MerchantID > 0 {
		var mPols []MerchantPolicy
		for _, p := range applicable {
			if p.TargetType == PolicyTargetMerchant && p.TargetID == in.MerchantID {
				mPols = append(mPols, p)
			}
		}
		if len(mPols) > 0 {
			tiers = append(tiers, policyTier{name: PolicyScopeMerchant, policies: mPols})
		}
	}

	// Tier 1: 商户所属分组
	if len(in.GroupIDs) > 0 {
		groupSet := make(map[uint64]struct{}, len(in.GroupIDs))
		for _, gid := range in.GroupIDs {
			if gid > 0 {
				groupSet[gid] = struct{}{}
			}
		}
		var gPols []MerchantPolicy
		for _, p := range applicable {
			if p.TargetType == PolicyTargetGroup {
				if _, ok := groupSet[p.TargetID]; ok {
					gPols = append(gPols, p)
				}
			}
		}
		if len(gPols) > 0 {
			tiers = append(tiers, policyTier{name: PolicyScopeGroup, policies: gPols})
		}
	}

	// Tier 2..N: 上级代理链（按从直属代理到顶层代理顺序，每一级独立成层以支持多级代理覆盖）
	seenAgent := make(map[uint64]struct{}, len(in.AgentChain))
	for _, aid := range in.AgentChain {
		if aid == 0 {
			continue
		}
		if _, dup := seenAgent[aid]; dup {
			continue
		}
		seenAgent[aid] = struct{}{}
		var aPols []MerchantPolicy
		for _, p := range applicable {
			if p.TargetType == PolicyTargetAgent && p.TargetID == aid {
				aPols = append(aPols, p)
			}
		}
		if len(aPols) > 0 {
			tiers = append(tiers, policyTier{name: PolicyScopeAgent, policies: aPols})
		}
	}
	return tiers
}

// amountInRange 校验交易金额是否满足产品的单笔限额与固定面额白名单约束：
// 当同时配置单笔区间 [minAmt, maxAmt] 与固定面额 fixedCSV 时，采用交集语义（须落入区间且命中任一固定面额）。
func amountInRange(amount, minAmt, maxAmt decimal.Decimal, fixedCSV string) bool {
	if amount.LessThanOrEqual(decimal.Zero) {
		return true
	}
	if minAmt.IsPositive() && amount.LessThan(minAmt) {
		return false
	}
	if maxAmt.IsPositive() && amount.GreaterThan(maxAmt) {
		return false
	}
	if strings.TrimSpace(fixedCSV) != "" {
		matched := false
		for _, tok := range conv.CSVToSlice(fixedCSV) {
			if fixed, err := decimal.NewFromString(tok); err == nil && fixed.Equal(amount) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func policyMatchesCandidate(p MerchantPolicy, c ProductCandidate) bool {
	// 精确产品级绑定：仅匹配对应 channel_product_id（支持同通道同 MID 下区分多个限额档位）
	if p.ChannelProductID > 0 {
		return p.ChannelProductID == c.ProductID
	}
	if p.ChannelCode != "" && !strings.EqualFold(p.ChannelCode, c.ChannelCode) {
		return false
	}
	if p.ChannelAccountID > 0 && p.ChannelAccountID != c.AccountID {
		return false
	}
	return true
}

func findBestRule(in RouteInput, method, country, currency, cardBIN string, rules []RouteRuleSpec) *RouteRuleSpec {
	groupSet := make(map[uint64]struct{}, len(in.GroupIDs))
	for _, gid := range in.GroupIDs {
		if gid > 0 {
			groupSet[gid] = struct{}{}
		}
	}

	var best *RouteRuleSpec
	inMCC := strings.TrimSpace(in.MCC)
	for i := range rules {
		r := &rules[i]
		// 支持全局默认(1)、商户分组(2)、指定商户(3)与指定应用 App(4)
		switch r.TargetType {
		case 1:
		case 2:
			if _, ok := groupSet[uint64(r.TargetID)]; !ok {
				continue
			}
		case 3:
			if uint64(r.TargetID) != in.MerchantID {
				continue
			}
		case 4:
			if in.AppID == 0 || uint64(r.TargetID) != in.AppID {
				continue
			}
		default:
			continue
		}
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
		if !amountInRange(in.Amount, r.MinAmount, r.MaxAmount, "") {
			continue
		}
		if best == nil || r.TargetType > best.TargetType || (r.TargetType == best.TargetType && r.Priority < best.Priority) {
			best = r
		}
	}
	return best
}

func targetMatches(t RouteRuleTargetSpec, productID, accountID int64, channelCode string) bool {
	if t.ProductID > 0 && t.ProductID == productID {
		return true
	}
	if t.AccountID > 0 && t.AccountID == accountID {
		return true
	}
	if t.ProductID == 0 && t.AccountID == 0 && t.ChannelCode != "" && strings.EqualFold(t.ChannelCode, channelCode) {
		return true
	}
	return false
}
