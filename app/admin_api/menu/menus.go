// Package menu 是收单运营管理端侧边栏导航分组与同源 iframe 链接的权威代码真相源（Single Source of Truth）。
// 同步至 platform_admin（POST /internal/v1/menus/sync）与本服务 /v1/menus 查询接口均直接引用本包 Catalog。
package menu

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"trade_go/app/admin_api/perm"
	"trade_go/pkg/platformclient"
)

const (
	// BizDomain 收单业务域标识，与 X-Internal-Caller 及 platform_admin GatewayProxy 配置保持一致。
	BizDomain = "acquiring"
	// HostPathRoot 宿主侧收单菜单路由根路径（对应 platform_admin 6.5 节 /ext/<BizDomain> 约束）。
	HostPathRoot = "/ext/acquiring"
	// IframeSrcPrefix 同源 iframe 页面加载路径前缀（对应 web/admin vite base /acquiring/）。
	IframeSrcPrefix = "/acquiring/"

	maxGroups        = 20
	maxTotalItems    = 200
	maxLabelLen      = 64
	maxHostPathLen   = 128
	maxIframeSrcLen  = 512
	maxItemPerms     = 20
	minSortOrder     = -10000
	maxSortOrder     = 10000
)

var groupIDPattern = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,63}$`)

// 一级菜单分组 ID 常量（均以 acquiring. 开头，符合 platform_admin 命名空间隔离校验）。
const (
	GroupOverview   = "acquiring.overview"
	GroupMerchant   = "acquiring.merchant"
	GroupTrade      = "acquiring.trade"
	GroupFinance    = "acquiring.finance"
	GroupChannel    = "acquiring.channel"
	GroupGovernance = "acquiring.governance"
)

// Catalog 为推送至 platform_admin（POST /internal/v1/menus/sync）的收单权威导航菜单目录。
// 宿主路由（Path）与 iframe 路径（Src）严格对齐 web/admin/src/App.tsx 与 navigation.ts，
// 所有权限码均引用 perm 包常量，并通过 Validate 在启动期、同步期与单元测试中强校验。
var Catalog = []platformclient.MenuGroup{
	{
		ID:        GroupOverview,
		Label:     "概览与报表",
		SortOrder: 10,
		Items: []platformclient.MenuItem{
			{
				Path:  "/ext/acquiring",
				Label: "运营总览",
				Src:   "/acquiring/",
			},
			{
				Path:        "/ext/acquiring/analytics",
				Label:       "数据看板与报表",
				Src:         "/acquiring/analytics",
				Permissions: []string{perm.DashboardView},
			},
		},
	},
	{
		ID:        GroupMerchant,
		Label:     "商户与接入",
		SortOrder: 20,
		Items: []platformclient.MenuItem{
			{
				Path:        "/ext/acquiring/merchants",
				Label:       "商户 / 代理",
				Src:         "/acquiring/merchants",
				Permissions: []string{perm.MerchantView, perm.FinanceView},
			},
			{
				Path:        "/ext/acquiring/merchants/referrers",
				Label:       "介绍人管理",
				Src:         "/acquiring/merchants/referrers",
				Permissions: []string{perm.MerchantView, perm.FinanceCommissionManage},
			},
			{
				Path:  "/ext/acquiring/merchants/templates",
				Label: "模板与批量修改",
				Src:   "/acquiring/merchants/templates",
				Permissions: []string{
					perm.MerchantKYBReview,
					perm.MerchantTemplateManage,
					perm.MerchantBatchEdit,
					perm.MerchantView,
				},
			},
			{
				Path:        "/ext/acquiring/access",
				Label:       "接入安全与收费",
				Src:         "/acquiring/access",
				Permissions: []string{perm.AccessView},
			},
		},
	},
	{
		ID:        GroupTrade,
		Label:     "交易与售后",
		SortOrder: 30,
		Items: []platformclient.MenuItem{
			{
				Path:        "/ext/acquiring/trades/payin",
				Label:       "代收订单 (PayIn)",
				Src:         "/acquiring/trades/payin",
				Permissions: []string{perm.TradePayinView},
			},
			{
				Path:        "/ext/acquiring/trades/payout",
				Label:       "代付订单 (PayOut)",
				Src:         "/acquiring/trades/payout",
				Permissions: []string{perm.TradePayoutView},
			},
			{
				Path:        "/ext/acquiring/trades/payout-batches",
				Label:       "批量代付 (Batch)",
				Src:         "/acquiring/trades/payout-batches",
				Permissions: []string{perm.TradePayoutView},
			},
			{
				Path:        "/ext/acquiring/trades/refunds",
				Label:       "退款管理",
				Src:         "/acquiring/trades/refunds",
				Permissions: []string{perm.DisputeView},
			},
			{
				Path:        "/ext/acquiring/disputes/pre-disputes",
				Label:       "预拒付管理",
				Src:         "/acquiring/disputes/pre-disputes",
				Permissions: []string{perm.DisputeView},
			},
			{
				Path:        "/ext/acquiring/disputes/chargebacks",
				Label:       "正式拒付管理",
				Src:         "/acquiring/disputes/chargebacks",
				Permissions: []string{perm.DisputeView},
			},
		},
	},
	{
		ID:        GroupFinance,
		Label:     "财务与清结算",
		SortOrder: 40,
		Items: []platformclient.MenuItem{
			{
				Path:        "/ext/acquiring/finance/accounts",
				Label:       "托管账户与流水",
				Src:         "/acquiring/finance/accounts",
				Permissions: []string{perm.FinanceView},
			},
			{
				Path:  "/ext/acquiring/finance/operations",
				Label: "提现、内充与调账",
				Src:   "/acquiring/finance/operations",
				Permissions: []string{
					perm.FinanceView,
					perm.FinanceWithdrawApprove,
					perm.FinanceDepositApprove,
					perm.FinanceAdjustCreate,
				},
			},
			{
				Path:  "/ext/acquiring/finance/settlement",
				Label: "清结算、返佣与对账",
				Src:   "/acquiring/finance/settlement",
				Permissions: []string{
					perm.FinanceView,
					perm.FinanceCommissionManage,
					perm.FinanceReconcileHandle,
				},
			},
		},
	},
	{
		ID:        GroupChannel,
		Label:     "渠道与路由",
		SortOrder: 50,
		Items: []platformclient.MenuItem{
			{
				Path:        "/ext/acquiring/channels",
				Label:       "通道列表",
				Src:         "/acquiring/channels",
				Permissions: []string{perm.ChannelView},
			},
			{
				Path:        "/ext/acquiring/channels/adapters",
				Label:       "适配器列表",
				Src:         "/acquiring/channels/adapters",
				Permissions: []string{perm.ChannelView},
			},
			{
				Path:        "/ext/acquiring/channels/test",
				Label:       "通道测试",
				Src:         "/acquiring/channels/test",
				Permissions: []string{perm.ChannelView, perm.ChannelManage},
			},
			{
				Path:        "/ext/acquiring/channels/routing",
				Label:       "通道路由策略",
				Src:         "/acquiring/channels/routing",
				Permissions: []string{perm.ChannelView, perm.ChannelRouteManage},
			},
			{
				Path:        "/ext/acquiring/channels/circuit",
				Label:       "通道熔断监控",
				Src:         "/acquiring/channels/circuit",
				Permissions: []string{perm.ChannelView, perm.ChannelRouteManage},
			},
			{
				Path:        "/ext/acquiring/channels/cost-audit",
				Label:       "通道产品成本变更记录",
				Src:         "/acquiring/channels/cost-audit",
				Permissions: []string{perm.ChannelView},
			},
			{
				Path:  "/ext/acquiring/channels/ops",
				Label: "余额、成本与治理",
				Src:   "/acquiring/channels/ops",
				Permissions: []string{
					perm.ChannelView,
					perm.ChannelManage,
					perm.ChannelPoolManage,
					perm.ChannelBalanceRefresh,
				},
			},
		},
	},
	{
		ID:        GroupGovernance,
		Label:     "风控与运营治理",
		SortOrder: 60,
		Items: []platformclient.MenuItem{
			{
				Path:        "/ext/acquiring/risk",
				Label:       "风控与监控预警",
				Src:         "/acquiring/risk",
				Permissions: []string{perm.RiskView},
			},
			{
				Path:        "/ext/acquiring/notify",
				Label:       "回调通知与模拟",
				Src:         "/acquiring/notify",
				Permissions: []string{perm.NotifyView},
			},
			{
				Path:        "/ext/acquiring/im",
				Label:       "IM 机器人与告警群",
				Src:         "/acquiring/im",
				Permissions: []string{perm.IMView},
			},
		},
	},
}

// CountItems 统计菜单分组目录中的页面总数。
func CountItems(groups []platformclient.MenuGroup) int {
	total := 0
	for _, g := range groups {
		total += len(g.Items)
	}
	return total
}

// Validate 按 platform_admin 多项目通用接入指南 6.5 节约束对菜单目录执行 fail-fast 校验：
//   - 分组数 1~20，页面总数不超过 200；
//   - group.id 须等于 acquiring 或以 acquiring. 开头、满足命名正则且全局唯一；
//   - item.path 须等于 /ext/acquiring 或以 /ext/acquiring/ 开头、不含 .. 与查询串且全局唯一；
//   - item.src 须为同源 /acquiring/ 相对路径，不含协议、//、\、.. 与控制字符；
//   - item.permissions 单项最多 20 个，且全部已在 perm.Catalog 中登记。
func Validate(groups []platformclient.MenuGroup) error {
	if len(groups) == 0 {
		return fmt.Errorf("menu: catalog must not be empty")
	}
	if len(groups) > maxGroups {
		return fmt.Errorf("menu: too many groups (%d > %d)", len(groups), maxGroups)
	}

	seenGroup := make(map[string]struct{}, len(groups))
	seenPath := make(map[string]struct{})
	seenSrc := make(map[string]struct{})
	totalItems := 0

	for _, g := range groups {
		if !validGroupID(g.ID) {
			return fmt.Errorf("menu: group id %q violates acquiring namespace or pattern", g.ID)
		}
		if _, dup := seenGroup[g.ID]; dup {
			return fmt.Errorf("menu: duplicate group id %q", g.ID)
		}
		seenGroup[g.ID] = struct{}{}

		if err := validateLabel("group "+g.ID, g.Label); err != nil {
			return err
		}
		if g.SortOrder < minSortOrder || g.SortOrder > maxSortOrder {
			return fmt.Errorf("menu: group %q sort_order %d out of range [%d, %d]", g.ID, g.SortOrder, minSortOrder, maxSortOrder)
		}
		if len(g.Items) == 0 {
			return fmt.Errorf("menu: group %q must contain at least one item", g.ID)
		}

		for _, item := range g.Items {
			totalItems++
			if totalItems > maxTotalItems {
				return fmt.Errorf("menu: too many menu items (> %d)", maxTotalItems)
			}
			if err := validateHostPath(item.Path); err != nil {
				return err
			}
			if _, dup := seenPath[item.Path]; dup {
				return fmt.Errorf("menu: duplicate host path %q", item.Path)
			}
			seenPath[item.Path] = struct{}{}

			if err := validateLabel("item "+item.Path, item.Label); err != nil {
				return err
			}
			if err := validateIframeSrc(item.Src); err != nil {
				return err
			}
			if _, dup := seenSrc[item.Src]; dup {
				return fmt.Errorf("menu: duplicate iframe src %q", item.Src)
			}
			seenSrc[item.Src] = struct{}{}

			if len(item.Permissions) > maxItemPerms {
				return fmt.Errorf("menu: item %q has too many permissions (%d > %d)", item.Path, len(item.Permissions), maxItemPerms)
			}
			for _, p := range item.Permissions {
				if !perm.IsRegistered(p) {
					return fmt.Errorf("menu: item %q references unregistered permission %q", item.Path, p)
				}
			}
		}
	}
	return nil
}

// FilterForUser 根据管理员是否为超管及其权限集合裁剪可见导航菜单，并自动剔除空分组。
func FilterForUser(groups []platformclient.MenuGroup, isSuper bool, perms map[string]struct{}) []platformclient.MenuGroup {
	out := make([]platformclient.MenuGroup, 0, len(groups))
	for _, g := range groups {
		visibleItems := make([]platformclient.MenuItem, 0, len(g.Items))
		for _, item := range g.Items {
			if canAccess(item.Permissions, isSuper, perms) {
				cp := item
				if len(item.Permissions) > 0 {
					cp.Permissions = append([]string(nil), item.Permissions...)
				}
				visibleItems = append(visibleItems, cp)
			}
		}
		if len(visibleItems) == 0 {
			continue
		}
		out = append(out, platformclient.MenuGroup{
			ID:        g.ID,
			Label:     g.Label,
			SortOrder: g.SortOrder,
			Items:     visibleItems,
		})
	}
	return out
}

func validGroupID(id string) bool {
	if id != BizDomain && !strings.HasPrefix(id, BizDomain+".") {
		return false
	}
	return groupIDPattern.MatchString(id)
}

func validateLabel(target, label string) error {
	trimmed := strings.TrimSpace(label)
	if trimmed == "" {
		return fmt.Errorf("menu: %s must have non-empty label", target)
	}
	if utf8.RuneCountInString(label) > maxLabelLen {
		return fmt.Errorf("menu: %s label exceeds %d chars", target, maxLabelLen)
	}
	if hasControlChar(label) {
		return fmt.Errorf("menu: %s label contains control char", target)
	}
	return nil
}

func validateHostPath(p string) error {
	if p != HostPathRoot && !strings.HasPrefix(p, HostPathRoot+"/") {
		return fmt.Errorf("menu: host path %q must equal %q or start with %q", p, HostPathRoot, HostPathRoot+"/")
	}
	if len(p) > maxHostPathLen {
		return fmt.Errorf("menu: host path %q exceeds %d chars", p, maxHostPathLen)
	}
	if strings.Contains(p, "..") || strings.Contains(p, "?") || strings.Contains(p, `\`) || hasControlChar(p) {
		return fmt.Errorf("menu: host path %q contains forbidden characters", p)
	}
	return nil
}

func validateIframeSrc(src string) error {
	if !strings.HasPrefix(src, IframeSrcPrefix) {
		return fmt.Errorf("menu: iframe src %q must start with %q", src, IframeSrcPrefix)
	}
	if len(src) > maxIframeSrcLen {
		return fmt.Errorf("menu: iframe src %q exceeds %d chars", src, maxIframeSrcLen)
	}
	if strings.HasPrefix(src, "//") || strings.Contains(src, "://") || strings.Contains(src, `\`) || strings.Contains(src, "..") || hasControlChar(src) {
		return fmt.Errorf("menu: iframe src %q contains forbidden characters", src)
	}
	return nil
}

func hasControlChar(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func canAccess(required []string, isSuper bool, perms map[string]struct{}) bool {
	if isSuper || len(required) == 0 {
		return true
	}
	for _, code := range required {
		if _, ok := perms[code]; ok {
			return true
		}
	}
	return false
}
