package svc

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/model"
	"trade_go/pkg/hotcache"
)

// 渠道域热更新缓存域（Scope）常量，写库后按精确域广播淘汰，避免无关缓存抖动。
const (
	CacheScopeAccount      = "account"       // 子商户 MID 凭据与账号状态缓存
	CacheScopeChannel      = "channel"       // 通道主表变更（联动清空全部账号 L1 缓存）
	CacheScopeCostRule     = "cost_rule"     // 通道成本与返佣规则（t_channel_cost_rule）
	CacheScopeProduct      = "product"       // 通道开通产品（t_channel_product）
	CacheScopeErrorMapping = "error_mapping" // 上游错误码映射（t_channel_error_mapping）
	CacheScopeBankMapping  = "bank_mapping"  // 通道银行编码映射（t_channel_bank）
	CacheScopeRoute        = "route"         // 路由规则与目标权重（t_route_rule + t_route_rule_target）
	CacheScopeDomain       = "domain"        // 全局/分国家域名池配置（t_channel_domain_pool）
	CacheScopePolicy       = "policy"        // 多主体（商户/商户组/代理）通道产品策略（t_merchant_channel_policy）
	CacheScopeCircuitRule  = "circuit_rule"  // 通道自动熔断规则（t_channel_circuit_rule）
	CacheScopeSchedule     = "schedule"      // 通道定时维护/营业窗口（t_channel_schedule）
	CacheScopeProxyPool    = "proxy_pool"    // 通道出口代理池（t_channel_proxy_pool）
	CacheScopeRoutePolicy  = "route_policy"  // 路由策略模板与规则明细（t_route_policy + t_route_rule）
	CacheScopeRouteBinding = "route_binding" // 商户组-分币种路由策略绑定（t_route_policy_binding）
)

// RouteRuleWithTargets 聚合单条启用中的路由规则及其按顺序排列的候选通道目标，便于路由引擎直接缓存与评分。
type RouteRuleWithTargets struct {
	Rule    model.TRouteRule         `json:"rule"`
	Targets []model.TRouteRuleTarget `json:"targets"`
}

// RoutePolicyWithRules 聚合单套启用中的路由策略模板及其子规则明细。
type RoutePolicyWithRules struct {
	Policy model.TRoutePolicy     `json:"policy"`
	Rules  []RouteRuleWithTargets `json:"rules"`
}

// ChannelConfigCache 统一托管通道域全部高频多行配置（成本、产品、路由、错误码映射、银行映射、域名池、策略、熔断规则、维护窗口、出口代理池、策略模板与绑定）的
// 「L1 进程内缓存 + SingleFlight + L2 Redis + Pub/Sub 跨副本热更新」。
type ChannelConfigCache struct {
	db            sqlx.SqlConn
	manager       *hotcache.Manager
	credLoader    *adapter.CachedCredentialLoader
	costRules     *hotcache.Cache[[]model.TChannelCostRule]
	products      *hotcache.Cache[[]model.TChannelProduct]
	errorMappings *hotcache.Cache[map[string]model.TChannelErrorMapping]
	bankMappings  *hotcache.Cache[map[string]string]
	routeRules    *hotcache.Cache[[]RouteRuleWithTargets]
	routePolicies *hotcache.Cache[[]RoutePolicyWithRules]
	routeBindings *hotcache.Cache[[]model.TRoutePolicyBinding]
	domains       *hotcache.Cache[[]model.TChannelDomainPool]
	policies      *hotcache.Cache[[]model.TMerchantChannelPolicy]
	circuitRules  *hotcache.Cache[[]model.TChannelCircuitRule]
	schedules     *hotcache.Cache[[]model.TChannelSchedule]
	proxies       *hotcache.Cache[map[string]model.TChannelProxyPool]
}

// NewChannelConfigCache 初始化通道高频配置二级缓存并自动向 hotcache.Manager 注册各作用域。
func NewChannelConfigCache(
	db sqlx.SqlConn,
	l2 hotcache.L2Store,
	manager *hotcache.Manager,
	credLoader *adapter.CachedCredentialLoader,
	ruleL1TTL, l2TTL time.Duration,
) *ChannelConfigCache {
	if ruleL1TTL <= 0 {
		ruleL1TTL = 60 * time.Second
	}
	if l2TTL <= 0 {
		l2TTL = 5 * time.Minute
	}

	cc := &ChannelConfigCache{
		db:         db,
		manager:    manager,
		credLoader: credLoader,
		costRules: hotcache.New[[]model.TChannelCostRule](hotcache.Options{
			L1TTL:    ruleL1TTL,
			L2TTL:    l2TTL,
			L2Prefix: "hotcache:channel:cost:",
			L2:       l2,
		}),
		products: hotcache.New[[]model.TChannelProduct](hotcache.Options{
			L1TTL:    ruleL1TTL,
			L2TTL:    l2TTL,
			L2Prefix: "hotcache:channel:product:",
			L2:       l2,
		}),
		errorMappings: hotcache.New[map[string]model.TChannelErrorMapping](hotcache.Options{
			L1TTL:    ruleL1TTL,
			L2TTL:    l2TTL,
			L2Prefix: "hotcache:channel:errmsg:",
			L2:       l2,
		}),
		bankMappings: hotcache.New[map[string]string](hotcache.Options{
			L1TTL:    ruleL1TTL,
			L2TTL:    l2TTL,
			L2Prefix: "hotcache:channel:bank:",
			L2:       l2,
		}),
		routeRules: hotcache.New[[]RouteRuleWithTargets](hotcache.Options{
			L1TTL:    minTTL(ruleL1TTL, 30*time.Second),
			L2TTL:    minTTL(l2TTL, 3*time.Minute),
			L2Prefix: "hotcache:channel:route:",
			L2:       l2,
		}),
		routePolicies: hotcache.New[[]RoutePolicyWithRules](hotcache.Options{
			L1TTL:    minTTL(ruleL1TTL, 30*time.Second),
			L2TTL:    minTTL(l2TTL, 3*time.Minute),
			L2Prefix: "hotcache:channel:rpolicy:",
			L2:       l2,
		}),
		routeBindings: hotcache.New[[]model.TRoutePolicyBinding](hotcache.Options{
			L1TTL:    minTTL(ruleL1TTL, 30*time.Second),
			L2TTL:    minTTL(l2TTL, 3*time.Minute),
			L2Prefix: "hotcache:channel:rbinding:",
			L2:       l2,
		}),
		domains: hotcache.New[[]model.TChannelDomainPool](hotcache.Options{
			L1TTL:    minTTL(ruleL1TTL, 30*time.Second),
			L2TTL:    minTTL(l2TTL, 3*time.Minute),
			L2Prefix: "hotcache:channel:domain:",
			L2:       l2,
		}),
		policies: hotcache.New[[]model.TMerchantChannelPolicy](hotcache.Options{
			L1TTL:    minTTL(ruleL1TTL, 30*time.Second),
			L2TTL:    minTTL(l2TTL, 3*time.Minute),
			L2Prefix: "hotcache:channel:policy:",
			L2:       l2,
		}),
		circuitRules: hotcache.New[[]model.TChannelCircuitRule](hotcache.Options{
			L1TTL:    minTTL(ruleL1TTL, 30*time.Second),
			L2TTL:    minTTL(l2TTL, 3*time.Minute),
			L2Prefix: "hotcache:channel:circuit:v2:",
			L2:       l2,
		}),
		schedules: hotcache.New[[]model.TChannelSchedule](hotcache.Options{
			L1TTL:    minTTL(ruleL1TTL, 30*time.Second),
			L2TTL:    minTTL(l2TTL, 3*time.Minute),
			L2Prefix: "hotcache:channel:schedule:",
			L2:       l2,
		}),
		proxies: hotcache.New[map[string]model.TChannelProxyPool](hotcache.Options{
			L1TTL:    minTTL(ruleL1TTL, 30*time.Second),
			L2TTL:    minTTL(l2TTL, 3*time.Minute),
			L2Prefix: "hotcache:channel:proxy:",
			L2:       l2,
		}),
	}

	if manager != nil {
		if credLoader != nil {
			manager.Register(CacheScopeAccount, credLoader)
			manager.Register(CacheScopeChannel, credLoader)
		}
		manager.Register(CacheScopeCostRule, cc.costRules)
		manager.Register(CacheScopeProduct, cc.products)
		manager.Register(CacheScopeErrorMapping, cc.errorMappings)
		manager.Register(CacheScopeBankMapping, cc.bankMappings)
		manager.Register(CacheScopeRoute, cc.routeRules)
		manager.Register(CacheScopeRoutePolicy, cc.routePolicies)
		manager.Register(CacheScopeRouteBinding, cc.routeBindings)
		manager.Register(CacheScopeDomain, cc.domains)
		manager.Register(CacheScopePolicy, cc.policies)
		manager.Register(CacheScopeCircuitRule, cc.circuitRules)
		manager.Register(CacheScopeSchedule, cc.schedules)
		manager.Register(CacheScopeProxyPool, cc.proxies)
	}
	return cc
}

// GetCostRules 获取指定通道与业务类型下所有启用中的上游成本与返佣规则（按 priority ASC 排序）。
func (c *ChannelConfigCache) GetCostRules(ctx context.Context, channelCode string, bizType int64) ([]model.TChannelCostRule, error) {
	ch := strings.TrimSpace(channelCode)
	key := fmt.Sprintf("%s:%d", strings.ToLower(ch), bizType)
	return c.costRules.GetOrLoad(ctx, key, func(loadCtx context.Context) ([]model.TChannelCostRule, error) {
		var rows []model.TChannelCostRule
		const q = "SELECT `id`,`rule_code`,`channel_product_id`,`channel_id`,`channel_code`,`channel_account_id`,`biz_type`,`fee_scene`," +
			"`card_scope`,`is_commercial`,`tier_type`,`tier_min_amount`,`tier_max_amount`,`calc_mode`,`rate`,`fixed_fee`,`min_fee`,`max_fee`," +
			"`fee_currency`,`priority`,`effective_at`,`expired_at`,`version`,`status`,`remark`,`created_at`,`updated_at` " +
			"FROM `t_channel_cost_rule` WHERE `channel_code` = ? AND `biz_type` = ? AND `status` = 1 ORDER BY `priority` ASC, `id` ASC"
		if err := c.db.QueryRowsCtx(loadCtx, &rows, q, ch, bizType); err != nil {
			return nil, err
		}
		return rows, nil
	})
}

// GetChannelProducts 获取指定业务类型、国家码与币种下所有启用中的通道产品列表（兼容 country_code=” 的全球产品）。
func (c *ChannelConfigCache) GetChannelProducts(ctx context.Context, bizType int64, countryCode, currency string) ([]model.TChannelProduct, error) {
	country := strings.ToUpper(strings.TrimSpace(countryCode))
	ccy := strings.ToUpper(strings.TrimSpace(currency))
	key := fmt.Sprintf("%d:%s:%s", bizType, country, ccy)
	return c.products.GetOrLoad(ctx, key, func(loadCtx context.Context) ([]model.TChannelProduct, error) {
		var rows []model.TChannelProduct
		const q = "SELECT `id`,`product_code`,`product_name`,`channel_id`,`channel_code`,`channel_account_id`,`account_code`,`biz_type`,`method_code`," +
			"`country_code`,`currency`,`channel_method_code`,`integration_mode`,`defer_pay`,`min_amount`,`max_amount`,`daily_limit`,`fixed_amounts`," +
			"`support_3ds`,`support_preauth`,`support_refund`,`settle_days`,`priority`,`status`,`remark`,`created_at`,`updated_at` " +
			"FROM `t_channel_product` WHERE `biz_type` = ? AND `currency` = ? AND (`country_code` = ? OR `country_code` = '') AND `status` = 1 ORDER BY `priority` ASC, `id` ASC"
		if err := c.db.QueryRowsCtx(loadCtx, &rows, q, bizType, ccy, country); err != nil {
			return nil, err
		}
		return rows, nil
	})
}

// GetErrorMappings 获取指定通道与业务类型的上游原始错误码映射表（key=raw_code），实现 O(1) 错误归一化。
func (c *ChannelConfigCache) GetErrorMappings(ctx context.Context, channelCode string, bizType int64) (map[string]model.TChannelErrorMapping, error) {
	ch := strings.TrimSpace(channelCode)
	key := fmt.Sprintf("%s:%d", strings.ToLower(ch), bizType)
	return c.errorMappings.GetOrLoad(ctx, key, func(loadCtx context.Context) (map[string]model.TChannelErrorMapping, error) {
		var rows []model.TChannelErrorMapping
		// biz_type=3 表示通用错误码映射，特定业务类型映射优先级高于通用映射
		const q = "SELECT `id`,`channel_code`,`biz_type`,`raw_code`,`std_code`,`error_category`,`is_final_fail`,`allow_failover`,`i18n_key`,`remark`,`created_at`,`updated_at` " +
			"FROM `t_channel_error_mapping` WHERE `channel_code` = ? AND `biz_type` IN (?, 3) ORDER BY `biz_type` DESC"
		if err := c.db.QueryRowsCtx(loadCtx, &rows, q, ch, bizType); err != nil {
			return nil, err
		}
		out := make(map[string]model.TChannelErrorMapping, len(rows))
		for _, r := range rows {
			out[r.RawCode] = r
		}
		return out, nil
	})
}

// GetBankMappings 获取指定通道在某国家的银行编码映射（key=平台标准 bank_code，value=上游 channel_bank_code）。
func (c *ChannelConfigCache) GetBankMappings(ctx context.Context, channelCode, countryCode string) (map[string]string, error) {
	ch := strings.TrimSpace(channelCode)
	country := strings.ToUpper(strings.TrimSpace(countryCode))
	key := fmt.Sprintf("%s:%s", strings.ToLower(ch), country)
	return c.bankMappings.GetOrLoad(ctx, key, func(loadCtx context.Context) (map[string]string, error) {
		var rows []model.TChannelBank
		const q = "SELECT `id`,`country_code`,`bank_code`,`bank_name`,`bank_short_name`,`swift_bic`,`channel_code`,`channel_bank_code`,`support_payin`,`support_payout`,`status`,`created_at`,`updated_at` " +
			"FROM `t_channel_bank` WHERE `channel_code` = ? AND `country_code` = ? AND `status` = 1"
		if err := c.db.QueryRowsCtx(loadCtx, &rows, q, ch, country); err != nil {
			return nil, err
		}
		out := make(map[string]string, len(rows))
		for _, r := range rows {
			out[r.BankCode] = r.ChannelBankCode
		}
		return out, nil
	})
}

// GetRouteRules 获取指定业务类型、国家与币种下所有启用中的路由规则及其目标候选通道。
func (c *ChannelConfigCache) GetRouteRules(ctx context.Context, bizType int64, countryCode, currency string) ([]RouteRuleWithTargets, error) {
	country := strings.ToUpper(strings.TrimSpace(countryCode))
	ccy := strings.ToUpper(strings.TrimSpace(currency))
	key := fmt.Sprintf("%d:%s:%s", bizType, country, ccy)
	return c.routeRules.GetOrLoad(ctx, key, func(loadCtx context.Context) ([]RouteRuleWithTargets, error) {
		var rules []model.TRouteRule
		const qRules = "SELECT `id`,`rule_code`,`rule_name`,`policy_id`,`biz_type`,`target_type`,`target_id`,`method_code`,`country_code`,`currency`," +
			"`mcc`,`card_bin_prefix`,`min_amount`,`max_amount`,`strategy`,`enable_failover`,`custom_cb_rate`,`consec_switch_cnt`,`priority`,`status`,`remark`,`created_at`,`updated_at` " +
			"FROM `t_route_rule` WHERE `policy_id` = 0 AND `biz_type` = ? AND `status` = 1 AND (`country_code` = ? OR `country_code` = '') AND (`currency` = ? OR `currency` = '') " +
			"ORDER BY `priority` ASC, `id` ASC"
		if err := c.db.QueryRowsCtx(loadCtx, &rules, qRules, bizType, country, ccy); err != nil {
			return nil, err
		}
		result := make([]RouteRuleWithTargets, 0, len(rules))
		const qTargets = "SELECT `id`,`rule_id`,`channel_product_id`,`channel_account_id`,`channel_code`,`weight`,`sort`,`status`,`created_at`,`updated_at` " +
			"FROM `t_route_rule_target` WHERE `rule_id` = ? AND `status` = 1 ORDER BY `sort` ASC, `id` ASC"
		for _, r := range rules {
			var targets []model.TRouteRuleTarget
			if err := c.db.QueryRowsCtx(loadCtx, &targets, qTargets, r.Id); err != nil {
				return nil, err
			}
			result = append(result, RouteRuleWithTargets{
				Rule:    r,
				Targets: targets,
			})
		}
		return result, nil
	})
}

// --- 热更新精准失效入口（写库成功后调用，同步清理 L2 Redis 并广播所有副本淘汰 L1 缓存）---

// InvalidateAccount 淘汰指定自定义通道/子商户账号编码的解密凭据 L1 缓存并广播全集群。
func (c *ChannelConfigCache) InvalidateAccount(ctx context.Context, code, reason string) error {
	return c.notify(ctx, CacheScopeAccount, strings.ToLower(strings.TrimSpace(code)), reason)
}

// InvalidateChannel 通道主表（域名/白名单/停用状态）变更时，清空全部账号 L1 缓存并广播全集群。
func (c *ChannelConfigCache) InvalidateChannel(ctx context.Context, reason string) error {
	return c.notify(ctx, CacheScopeChannel, "", reason)
}

// InvalidateCostRules 淘汰指定通道代收/代付成本规则的 L2 Redis 与全集群 L1 缓存。
func (c *ChannelConfigCache) InvalidateCostRules(ctx context.Context, channelCode, reason string) error {
	ch := strings.ToLower(strings.TrimSpace(channelCode))
	if ch != "" {
		_ = c.costRules.Delete(ctx, fmt.Sprintf("%s:1", ch))
		_ = c.costRules.Delete(ctx, fmt.Sprintf("%s:2", ch))
	}
	return c.notify(ctx, CacheScopeCostRule, "", reason)
}

// InvalidateProducts 淘汰通道产品缓存并广播全集群。
func (c *ChannelConfigCache) InvalidateProducts(ctx context.Context, bizType int64, countryCode, currency, reason string) error {
	if currency != "" {
		key := fmt.Sprintf("%d:%s:%s", bizType, strings.ToUpper(strings.TrimSpace(countryCode)), strings.ToUpper(strings.TrimSpace(currency)))
		_ = c.products.Delete(ctx, key)
	}
	return c.notify(ctx, CacheScopeProduct, "", reason)
}

// InvalidateErrorMappings 淘汰指定通道错误码映射的 L2 与全集群 L1 缓存。
func (c *ChannelConfigCache) InvalidateErrorMappings(ctx context.Context, channelCode, reason string) error {
	ch := strings.ToLower(strings.TrimSpace(channelCode))
	if ch != "" {
		_ = c.errorMappings.Delete(ctx, fmt.Sprintf("%s:1", ch))
		_ = c.errorMappings.Delete(ctx, fmt.Sprintf("%s:2", ch))
	}
	return c.notify(ctx, CacheScopeErrorMapping, "", reason)
}

// InvalidateBanks 淘汰指定通道与国家的银行映射缓存并广播全集群。
func (c *ChannelConfigCache) InvalidateBanks(ctx context.Context, channelCode, countryCode, reason string) error {
	if channelCode != "" && countryCode != "" {
		key := fmt.Sprintf("%s:%s", strings.ToLower(strings.TrimSpace(channelCode)), strings.ToUpper(strings.TrimSpace(countryCode)))
		_ = c.bankMappings.Delete(ctx, key)
	}
	return c.notify(ctx, CacheScopeBankMapping, "", reason)
}

// InvalidateRoutes 淘汰路由规则缓存并广播全集群。
func (c *ChannelConfigCache) InvalidateRoutes(ctx context.Context, bizType int64, countryCode, currency, reason string) error {
	if currency != "" {
		key := fmt.Sprintf("%d:%s:%s", bizType, strings.ToUpper(strings.TrimSpace(countryCode)), strings.ToUpper(strings.TrimSpace(currency)))
		_ = c.routeRules.Delete(ctx, key)
	}
	return c.notify(ctx, CacheScopeRoute, "", reason)
}

// GetRoutePolicies 获取指定业务类型与币种下启用中的策略模板及其产品规则明细（L1+L2 热更缓存）。
func (c *ChannelConfigCache) GetRoutePolicies(ctx context.Context, bizType int64, currency string) ([]RoutePolicyWithRules, error) {
	if c == nil || c.routePolicies == nil {
		return nil, nil
	}
	ccy := strings.ToUpper(strings.TrimSpace(currency))
	key := fmt.Sprintf("%d:%s", bizType, ccy)
	return c.routePolicies.GetOrLoad(ctx, key, func(loadCtx context.Context) ([]RoutePolicyWithRules, error) {
		var pols []model.TRoutePolicy
		const qPol = "SELECT `id`,`policy_code`,`policy_name`,`biz_type`,`currency`,`is_default`,`check_product_scope`,`skip_open_cb`,`skip_limit_exceeded`," +
			"`skip_off_hours`,`skip_low_balance`,`prefer_drain_payout`,`auto_failover`,`max_failover_retries`,`status`,`description`,`created_at`,`updated_at` " +
			"FROM `t_route_policy` WHERE `biz_type` = ? AND `currency` = ? AND `status` = 1 ORDER BY `is_default` DESC, `id` ASC"
		if err := c.db.QueryRowsCtx(loadCtx, &pols, qPol, bizType, ccy); err != nil {
			return nil, err
		}
		if len(pols) == 0 {
			return nil, nil
		}
		const qRules = "SELECT `id`,`rule_code`,`rule_name`,`policy_id`,`biz_type`,`target_type`,`target_id`,`method_code`,`country_code`,`currency`," +
			"`mcc`,`card_bin_prefix`,`min_amount`,`max_amount`,`strategy`,`enable_failover`,`custom_cb_rate`,`consec_switch_cnt`,`priority`,`status`,`remark`,`created_at`,`updated_at` " +
			"FROM `t_route_rule` WHERE `policy_id` = ? AND `status` = 1 ORDER BY `priority` ASC, `id` ASC"
		const qTargets = "SELECT `id`,`rule_id`,`channel_product_id`,`channel_account_id`,`channel_code`,`weight`,`sort`,`status`,`created_at`,`updated_at` " +
			"FROM `t_route_rule_target` WHERE `rule_id` = ? AND `status` = 1 ORDER BY `sort` ASC, `id` ASC"
		out := make([]RoutePolicyWithRules, 0, len(pols))
		for _, p := range pols {
			var rRows []model.TRouteRule
			if err := c.db.QueryRowsCtx(loadCtx, &rRows, qRules, p.Id); err != nil {
				return nil, err
			}
			rulesWithTargets := make([]RouteRuleWithTargets, 0, len(rRows))
			for _, r := range rRows {
				var tRows []model.TRouteRuleTarget
				if err := c.db.QueryRowsCtx(loadCtx, &tRows, qTargets, r.Id); err != nil {
					return nil, err
				}
				rulesWithTargets = append(rulesWithTargets, RouteRuleWithTargets{Rule: r, Targets: tRows})
			}
			out = append(out, RoutePolicyWithRules{Policy: p, Rules: rulesWithTargets})
		}
		return out, nil
	})
}

// GetRoutePolicyBindings 获取指定业务类型与币种下所有启用中的商户组模板绑定关系（L1+L2 热更缓存）。
func (c *ChannelConfigCache) GetRoutePolicyBindings(ctx context.Context, bizType int64, currency string) ([]model.TRoutePolicyBinding, error) {
	if c == nil || c.routeBindings == nil {
		return nil, nil
	}
	ccy := strings.ToUpper(strings.TrimSpace(currency))
	key := fmt.Sprintf("%d:%s", bizType, ccy)
	return c.routeBindings.GetOrLoad(ctx, key, func(loadCtx context.Context) ([]model.TRoutePolicyBinding, error) {
		var rows []model.TRoutePolicyBinding
		const q = "SELECT `id`,`group_id`,`biz_type`,`currency`,`policy_id`,`priority`,`status`,`created_at`,`updated_at` " +
			"FROM `t_route_policy_binding` WHERE `biz_type` = ? AND `currency` = ? AND `status` = 1 ORDER BY `priority` ASC, `id` ASC"
		if err := c.db.QueryRowsCtx(loadCtx, &rows, q, bizType, ccy); err != nil {
			return nil, err
		}
		return rows, nil
	})
}

// InvalidateRoutePolicies 淘汰路由策略模板缓存并广播全集群热更新。
func (c *ChannelConfigCache) InvalidateRoutePolicies(ctx context.Context, bizType int64, currency, reason string) error {
	if c != nil && c.routePolicies != nil && currency != "" {
		_ = c.routePolicies.Delete(ctx, fmt.Sprintf("%d:%s", bizType, strings.ToUpper(strings.TrimSpace(currency))))
	}
	return c.notify(ctx, CacheScopeRoutePolicy, "", reason)
}

// InvalidateRouteBindings 淘汰商户组模板绑定缓存并广播全集群热更新。
func (c *ChannelConfigCache) InvalidateRouteBindings(ctx context.Context, bizType int64, currency, reason string) error {
	if c != nil && c.routeBindings != nil && currency != "" {
		_ = c.routeBindings.Delete(ctx, fmt.Sprintf("%d:%s", bizType, strings.ToUpper(strings.TrimSpace(currency))))
	}
	return c.notify(ctx, CacheScopeRouteBinding, "", reason)
}

// GetActiveDomains 获取所有启用中的域名池记录（带 L1 + SingleFlight + L2 Redis 热更新缓存）。
func (c *ChannelConfigCache) GetActiveDomains(ctx context.Context) ([]model.TChannelDomainPool, error) {
	if c == nil || c.domains == nil {
		return nil, nil
	}
	return c.domains.GetOrLoad(ctx, "active", func(loadCtx context.Context) ([]model.TChannelDomainPool, error) {
		var rows []model.TChannelDomainPool
		const q = "SELECT `id`,`domain_name`,`domain_type`,`domain_url`,`country_code`,`status`,`remark`,`created_at`,`updated_at` " +
			"FROM `t_channel_domain_pool` WHERE `status` = 1 ORDER BY `id` ASC"
		if err := c.db.QueryRowsCtx(loadCtx, &rows, q); err != nil {
			return nil, err
		}
		return rows, nil
	})
}

// EffectiveDomains 表示从数据库域名池（t_channel_domain_pool）热更新解析出的五类兜底域名。
type EffectiveDomains struct {
	CallbackDomain string // 异步回调域名（domain_type=1）
	ReturnDomain   string // 同步跳转域名（domain_type=2）
	CheckoutDomain string // 收银台域名（domain_type=3）
	GatewayDomain  string // 商户 API 网关域名（domain_type=4）
	LoginDomain    string // 商户/代理登录域名（domain_type=5）
}

// ResolveDefaultDomains 从数据库域名池热更缓存解析兜底域名（单一配置源，无需 YAML 与重启），优先级：
// 1. 启用中的指定国家专属域名（country_code == country）；
// 2. 启用中的全局通用域名（country_code == ""）。
func (c *ChannelConfigCache) ResolveDefaultDomains(ctx context.Context, countryCode string) EffectiveDomains {
	var out EffectiveDomains
	if c == nil {
		return out
	}
	rows, err := c.GetActiveDomains(ctx)
	if err != nil || len(rows) == 0 {
		return out
	}

	country := strings.ToUpper(strings.TrimSpace(countryCode))
	var (
		globalByType  = make(map[int64]string, 5)
		countryByType = make(map[int64]string, 5)
	)
	for _, r := range rows {
		u := normalizeDomain(r.DomainUrl)
		if u == "" {
			continue
		}
		rc := strings.ToUpper(strings.TrimSpace(r.CountryCode))
		if rc == "" {
			if _, exists := globalByType[r.DomainType]; !exists {
				globalByType[r.DomainType] = u
			}
		} else if country != "" && rc == country {
			if _, exists := countryByType[r.DomainType]; !exists {
				countryByType[r.DomainType] = u
			}
		}
	}

	pick := func(domainType int64) string {
		if u := countryByType[domainType]; u != "" {
			return u
		}
		return globalByType[domainType]
	}
	out.CallbackDomain = pick(1)
	out.ReturnDomain = pick(2)
	out.CheckoutDomain = pick(3)
	out.GatewayDomain = pick(4)
	out.LoginDomain = pick(5)
	return out
}

// InvalidateDomains 淘汰域名池二级缓存并联动淘汰全集群通道/账号 L1 凭据缓存（实现零重启即时生效）。
func (c *ChannelConfigCache) InvalidateDomains(ctx context.Context, reason string) error {
	if c != nil && c.domains != nil {
		_ = c.domains.Delete(ctx, "active")
	}
	_ = c.notify(ctx, CacheScopeDomain, "", reason)
	return c.notify(ctx, CacheScopeChannel, "", reason)
}

// GetTargetPolicies 获取指定主体（1:商户 / 2:商户组 / 3:代理）在指定业务类型下启用中的全部通道策略（L1+L2 热更缓存）。
func (c *ChannelConfigCache) GetTargetPolicies(ctx context.Context, targetType int64, targetID uint64, bizType int64) ([]model.TMerchantChannelPolicy, error) {
	if c == nil || c.policies == nil || targetID == 0 {
		return nil, nil
	}
	key := fmt.Sprintf("%d:%d:%d", targetType, targetID, bizType)
	return c.policies.GetOrLoad(ctx, key, func(loadCtx context.Context) ([]model.TMerchantChannelPolicy, error) {
		var rows []model.TMerchantChannelPolicy
		const q = "SELECT `id`,`biz_type`,`target_type`,`target_id`,`app_id`,`channel_product_id`,`channel_code`,`channel_account_id`," +
			"`method_code`,`currency`,`policy_type`,`allow_failover`,`weight_override`,`daily_limit`,`monthly_limit`,`status`,`remark`,`created_at`,`updated_at` " +
			"FROM `t_merchant_channel_policy` WHERE `target_type` = ? AND `target_id` = ? AND `biz_type` = ? AND `status` = 1 ORDER BY `id` ASC"
		if err := c.db.QueryRowsCtx(loadCtx, &rows, q, targetType, targetID, bizType); err != nil {
			return nil, err
		}
		return rows, nil
	})
}

// InvalidatePolicies 淘汰受影响主体的通道策略 L2 Redis 与全集群 L1 缓存，实现批量配置与代理继承调整零重启即时生效。
func (c *ChannelConfigCache) InvalidatePolicies(ctx context.Context, targetType int64, targetIDs []uint64, reason string) error {
	if c != nil && c.policies != nil {
		for _, tid := range targetIDs {
			if tid == 0 {
				continue
			}
			_ = c.policies.Delete(ctx, fmt.Sprintf("%d:%d:1", targetType, tid))
			_ = c.policies.Delete(ctx, fmt.Sprintf("%d:%d:2", targetType, tid))
		}
	}
	return c.notify(ctx, CacheScopePolicy, "", reason)
}

// GetCircuitRules 获取指定业务类型下所有启用中的通道自动熔断规则（L1+L2 热更缓存）。
func (c *ChannelConfigCache) GetCircuitRules(ctx context.Context, bizType int64) ([]model.TChannelCircuitRule, error) {
	if c == nil || c.circuitRules == nil {
		return nil, nil
	}
	key := fmt.Sprintf("%d", bizType)
	return c.circuitRules.GetOrLoad(ctx, key, func(loadCtx context.Context) ([]model.TChannelCircuitRule, error) {
		var rows []model.TChannelCircuitRule
		const q = "SELECT `id`,`rule_code`,`rule_name`,`biz_type`,`channel_code`,`channel_account_id`,`window_seconds`,`min_requests`," +
			"`min_success_rate`,`max_consec_fails`,`max_avg_latency_ms`,`timeout_threshold_ms`,`recover_rate`,`trigger_mode`,`action_type`,`degrade_weight`,`cooldown_seconds`," +
			"`half_open_probes`,`auto_recover`,`notify_enabled`,`status`,`remark`,`created_at`,`updated_at` " +
			"FROM `t_channel_circuit_rule` WHERE `biz_type` IN (0, ?) AND `status` = 1 ORDER BY `id` ASC"
		if err := c.db.QueryRowsCtx(loadCtx, &rows, q, bizType); err != nil {
			return nil, err
		}
		return rows, nil
	})
}

// InvalidateCircuitRules 淘汰代收/代付熔断规则缓存并广播全集群热更新。
func (c *ChannelConfigCache) InvalidateCircuitRules(ctx context.Context, reason string) error {
	if c != nil && c.circuitRules != nil {
		_ = c.circuitRules.Delete(ctx, "1")
		_ = c.circuitRules.Delete(ctx, "2")
	}
	return c.notify(ctx, CacheScopeCircuitRule, "", reason)
}

// GetActiveSchedules 获取所有启用中的通道维护/营业计划窗口（L1+L2 热更缓存）。
func (c *ChannelConfigCache) GetActiveSchedules(ctx context.Context) ([]model.TChannelSchedule, error) {
	if c == nil || c.schedules == nil {
		return nil, nil
	}
	return c.schedules.GetOrLoad(ctx, "active", func(loadCtx context.Context) ([]model.TChannelSchedule, error) {
		var rows []model.TChannelSchedule
		const q = "SELECT `id`,`schedule_code`,`schedule_name`,`scope_type`,`scope_id`,`action_type`,`target_weight`,`schedule_type`," +
			"`timezone`,`weekdays`,`start_time`,`end_time`,`start_at`,`end_at`,`status`,`remark`,`created_at`,`updated_at` " +
			"FROM `t_channel_schedule` WHERE `status` = 1 ORDER BY `id` ASC"
		if err := c.db.QueryRowsCtx(loadCtx, &rows, q); err != nil {
			return nil, err
		}
		return rows, nil
	})
}

// InvalidateSchedules 淘汰通道维护/营业计划缓存并广播全集群热更新。
func (c *ChannelConfigCache) InvalidateSchedules(ctx context.Context, reason string) error {
	if c != nil && c.schedules != nil {
		_ = c.schedules.Delete(ctx, "active")
	}
	return c.notify(ctx, CacheScopeSchedule, "", reason)
}

// GetActiveProxies 获取所有启用中的出口代理池映射（key=小写 proxy_name，L1+L2 热更缓存）。
func (c *ChannelConfigCache) GetActiveProxies(ctx context.Context) (map[string]model.TChannelProxyPool, error) {
	if c == nil || c.proxies == nil {
		return nil, nil
	}
	return c.proxies.GetOrLoad(ctx, "active", func(loadCtx context.Context) (map[string]model.TChannelProxyPool, error) {
		var rows []model.TChannelProxyPool
		const q = "SELECT `id`,`proxy_name`,`proxy_type`,`endpoint`,`auth_ciphertext`,`egress_ip`,`status`,`remark`,`created_at`,`updated_at` " +
			"FROM `t_channel_proxy_pool` WHERE `status` = 1 ORDER BY `id` ASC"
		if err := c.db.QueryRowsCtx(loadCtx, &rows, q); err != nil {
			return nil, err
		}
		out := make(map[string]model.TChannelProxyPool, len(rows))
		for _, r := range rows {
			out[strings.ToLower(strings.TrimSpace(r.ProxyName))] = r
		}
		return out, nil
	})
}

// InvalidateProxies 淘汰出口代理池缓存并联动淘汰全集群账号凭据缓存，确保出口代理切换零重启即时生效。
func (c *ChannelConfigCache) InvalidateProxies(ctx context.Context, reason string) error {
	if c != nil && c.proxies != nil {
		_ = c.proxies.Delete(ctx, "active")
	}
	_ = c.notify(ctx, CacheScopeProxyPool, "", reason)
	return c.notify(ctx, CacheScopeChannel, "", reason)
}

// InvalidateAll 清空通道域全部 L1 缓存并向全集群广播热更新。
func (c *ChannelConfigCache) InvalidateAll(ctx context.Context, reason string) error {
	return c.notify(ctx, hotcache.ScopeAll, "", reason)
}

func (c *ChannelConfigCache) notify(ctx context.Context, scope, key, reason string) error {
	if c == nil || c.manager == nil {
		return nil
	}
	return c.manager.NotifyChange(ctx, scope, key, reason)
}

func minTTL(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
