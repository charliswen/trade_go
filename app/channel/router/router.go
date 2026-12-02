// Package router 提供渠道域纯内存、零外部 I/O、零 float64 的核心领域算法：
// 1. 通道支持的国家与币种列表归一化与精确匹配（含 "*" 全局通配符）；
// 2. 智能路由候选筛选、商户黑白名单/锁定策略叠加、路由规则匹配与多维排序；
// 3. 基准汇率直查、倒数换算与 USD 交叉汇率高精度计算。
package router

import (
	"fmt"
	"sort"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/pkg/conv"
	"github.com/charliswen/trade_go/pkg/payutil"
)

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

// RouteInput 描述一次路由选路请求的交易上下文。
type RouteInput struct {
	BizType         int32
	MerchantID      uint64
	MethodCode      string
	CountryCode     string
	Currency        string
	Amount          decimal.Decimal
	CardBIN         string
	ExcludeChannels []string
}

// ProductCandidate 描述一个已启用且待评估的“通道 + MID 账号 + 产品”候选单元。
type ProductCandidate struct {
	ProductID                int64
	AccountID                int64
	ChannelCode              string
	AccountCode              string
	AdapterCode              string
	CallbackDomain           string
	ReturnDomain             string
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
	ChannelEnabled           bool
	AccountEnabled           bool
	ProductEnabled           bool
}

// MerchantPolicy 描述商户专属通道策略（1:白名单 2:黑名单 3:权重覆盖 4:锁定禁止切换）。
type MerchantPolicy struct {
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
	RuleCode       string
	TargetType     int64 // 1:全局 2:分组 3:商户 4:应用
	TargetID       int64
	MethodCode     string
	CountryCode    string
	Currency       string
	CardBINPrefix  string
	MinAmount      decimal.Decimal
	MaxAmount      decimal.Decimal
	EnableFailover bool
	Priority       int64
	Targets        []RouteRuleTargetSpec
}

// SelectedCandidate 表示通过全部规则过滤并排序后的最终路由候选通道。
type SelectedCandidate struct {
	ChannelCode              string
	AccountCode              string
	AdapterCode              string
	CallbackDomain           string
	ReturnDomain             string
	SupportPartialAutoRefund bool
	AllowFailover            bool
	EffectiveWeight          int64
	SortOrder                int64
	MatchedRuleCode          string
}

// EvaluateRoute 执行确定性纯内存智能路由筛选与排序：
// 1. 过滤停用通道/账号/产品、国家与币种范围、支付方式、单笔限额、固定面额及排除通道；
// 2. 叠加商户专属黑名单、锁定通道、白名单与权重覆盖策略；
// 3. 匹配最高优先级路由规则并按（命中规则 > 排序值 ASC > 权重 DESC > 账号编码 ASC）输出候选列表。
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

	// 1. 基础资质、国家/币种范围、方式、限额与排除列表过滤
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

	// 2. 筛选适用于当前方式/币种的商户策略，分别识别锁定(4)/白名单(1)/黑名单(2)/覆盖(3)
	activePolicies := make([]MerchantPolicy, 0, len(policies))
	hasLocked := false
	hasWhitelist := false
	for _, p := range policies {
		if p.MethodCode != "" && method != "" && !strings.EqualFold(p.MethodCode, method) {
			continue
		}
		if p.Currency != "" && currency != "" && !strings.EqualFold(p.Currency, currency) {
			continue
		}
		activePolicies = append(activePolicies, p)
		switch p.PolicyType {
		case 4:
			hasLocked = true
		case 1:
			hasWhitelist = true
		}
	}

	type scored struct {
		cand          SelectedCandidate
		productID     int64
		accountID     int64
		locked        bool
		ruleMatched   bool
		policyApplied bool
	}

	items := make([]scored, 0, len(eligible))
	for _, c := range eligible {
		blacklisted := false
		lockedMatch := false
		whitelistMatch := false
		weight := c.DefaultWeight
		if weight <= 0 {
			weight = 100
		}
		allowFailover := in.BizType == 1 // 默认仅代收允许自动级联切通道，代付保守关闭
		policySetFailover := false

		for _, p := range activePolicies {
			if !policyMatchesCandidate(p, c) {
				continue
			}
			switch p.PolicyType {
			case 2:
				blacklisted = true
			case 4:
				lockedMatch = true
				allowFailover = false
				policySetFailover = true
				if p.WeightOverride >= 0 {
					weight = p.WeightOverride
				}
			case 1:
				whitelistMatch = true
				allowFailover = p.AllowFailover
				policySetFailover = true
				if p.WeightOverride >= 0 {
					weight = p.WeightOverride
				}
			case 3:
				allowFailover = p.AllowFailover
				policySetFailover = true
				if p.WeightOverride >= 0 {
					weight = p.WeightOverride
				}
			}
		}

		if blacklisted {
			continue
		}
		if hasLocked && !lockedMatch {
			continue
		}
		if !hasLocked && hasWhitelist && !whitelistMatch {
			continue
		}

		items = append(items, scored{
			cand: SelectedCandidate{
				ChannelCode:              c.ChannelCode,
				AccountCode:              c.AccountCode,
				AdapterCode:              c.AdapterCode,
				CallbackDomain:           c.CallbackDomain,
				ReturnDomain:             c.ReturnDomain,
				SupportPartialAutoRefund: c.SupportPartialAutoRefund,
				AllowFailover:            allowFailover,
				EffectiveWeight:          weight,
				SortOrder:                1000,
			},
			productID:     c.ProductID,
			accountID:     c.AccountID,
			locked:        lockedMatch,
			policyApplied: policySetFailover,
		})
	}
	if len(items) == 0 {
		return nil
	}

	// 3. 查找最精准匹配的路由规则（按生效维度特异性降序、priority 升序）
	matchedRule := findBestRule(in, method, country, currency, cardBIN, rules)
	if matchedRule != nil && len(matchedRule.Targets) > 0 {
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

	// 4. 稳定排序：命中规则优先 -> SortOrder 升序 -> EffectiveWeight 降序 -> AccountCode 升序
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].ruleMatched != items[j].ruleMatched {
			return items[i].ruleMatched
		}
		if items[i].cand.SortOrder != items[j].cand.SortOrder {
			return items[i].cand.SortOrder < items[j].cand.SortOrder
		}
		if items[i].cand.EffectiveWeight != items[j].cand.EffectiveWeight {
			return items[i].cand.EffectiveWeight > items[j].cand.EffectiveWeight
		}
		return items[i].cand.AccountCode < items[j].cand.AccountCode
	})

	out := make([]SelectedCandidate, 0, len(items))
	for _, it := range items {
		out = append(out, it.cand)
	}
	return out
}

// ComputeInverseRate 计算正向汇率的精确倒数（保留 8 位小数，与 t_fx_rate.rate DECIMAL(18,8) 一致）。
func ComputeInverseRate(directRate decimal.Decimal) (decimal.Decimal, error) {
	if directRate.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero, fmt.Errorf("router: fx rate must be positive, got %s", directRate)
	}
	return decimal.NewFromInt(1).DivRound(directRate, 8), nil
}

// ComputeCrossRateViaPivot 通过锚定币种（如 USD）计算 base->quote 交叉汇率：
// 若 1 pivot = basePerPivot base 且 1 pivot = quotePerPivot quote，则 1 base = (quotePerPivot / basePerPivot) quote。
func ComputeCrossRateViaPivot(basePerPivot, quotePerPivot decimal.Decimal) (decimal.Decimal, error) {
	if basePerPivot.LessThanOrEqual(decimal.Zero) || quotePerPivot.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero, fmt.Errorf("router: pivot rates must be positive")
	}
	return quotePerPivot.DivRound(basePerPivot, 8), nil
}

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
	if !strings.EqualFold(p.ChannelCode, c.ChannelCode) {
		return false
	}
	if p.ChannelAccountID > 0 && p.ChannelAccountID != c.AccountID {
		return false
	}
	return true
}

func findBestRule(in RouteInput, method, country, currency, cardBIN string, rules []RouteRuleSpec) *RouteRuleSpec {
	var best *RouteRuleSpec
	for i := range rules {
		r := &rules[i]
		// 仅匹配全局默认(1)或当前指定商户(3)
		switch r.TargetType {
		case 1:
		case 3:
			if uint64(r.TargetID) != in.MerchantID {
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
