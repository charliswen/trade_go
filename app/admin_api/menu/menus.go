// Package menu 是收单运营管理端侧边栏菜单与 iframe 路由链接的权威代码真相源（Single Source of Truth）。
// 同步至 platform_admin（POST /internal/v1/menus/sync）与本服务 /v1/menus 查询接口均直接引用本包 Catalog。
package menu

import (
	"fmt"
	"strings"

	"trade_go/app/admin_api/perm"
	"trade_go/pkg/platformclient"
)

const (
	// CodePrefix 约定所有收单菜单编码统一以 acquiring.menu. 开头，与其它业务域隔离。
	CodePrefix = "acquiring.menu."
	// PathPrefix 约定所有收单前端页面路由统一以 /acquiring/ 开头（与 web/admin vite base 保持一致）。
	PathPrefix = "/acquiring/"
)

// 一级菜单分组编码常量。
const (
	GroupOverview   = "acquiring.menu.overview"
	GroupMerchant   = "acquiring.menu.merchant"
	GroupTrade      = "acquiring.menu.trade"
	GroupFinance    = "acquiring.menu.finance"
	GroupChannel    = "acquiring.menu.channel"
	GroupGovernance = "acquiring.menu.governance"
)

// Catalog 为推送至 platform_admin（POST /internal/v1/menus/sync）的收单权威菜单目录。
// 所有页面路径与 web/admin/src/App.tsx 及 web/admin/src/config/navigation.ts 严格对齐，
// 所有权限码均引用 perm 包常量，并通过 Validate 在同步期与单元测试中强校验。
var Catalog = []platformclient.MenuItem{
	// 1. 概览与报表
	{
		Code:     GroupOverview,
		Name:     "概览与报表",
		NodeType: platformclient.MenuNodeTypeGroup,
		Icon:     "layout-dashboard",
		Sort:     10,
		Visible:  true,
	},
	{
		Code:       "acquiring.menu.overview.home",
		ParentCode: GroupOverview,
		Name:       "运营总览",
		NodeType:   platformclient.MenuNodeTypePage,
		Path:       "/acquiring/",
		Icon:       "layout-dashboard",
		Sort:       10,
		Visible:    true,
	},
	{
		Code:        "acquiring.menu.overview.analytics",
		ParentCode:  GroupOverview,
		Name:        "数据看板与报表",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/analytics",
		Icon:        "bar-chart-3",
		Permissions: []string{perm.DashboardView},
		Sort:        20,
		Visible:     true,
	},

	// 2. 商户与接入
	{
		Code:     GroupMerchant,
		Name:     "商户与接入",
		NodeType: platformclient.MenuNodeTypeGroup,
		Icon:     "building-2",
		Sort:     20,
		Visible:  true,
	},
	{
		Code:        "acquiring.menu.merchant.list",
		ParentCode:  GroupMerchant,
		Name:        "商户 / 代理",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/merchants",
		Icon:        "building-2",
		Permissions: []string{perm.MerchantView, perm.FinanceView},
		Sort:        10,
		Visible:     true,
	},
	{
		Code:        "acquiring.menu.merchant.referrers",
		ParentCode:  GroupMerchant,
		Name:        "介绍人管理",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/merchants/referrers",
		Icon:        "user-check",
		Permissions: []string{perm.MerchantView, perm.FinanceCommissionManage},
		Sort:        20,
		Visible:     true,
	},
	{
		Code:       "acquiring.menu.merchant.templates",
		ParentCode: GroupMerchant,
		Name:       "模板与批量修改",
		NodeType:   platformclient.MenuNodeTypePage,
		Path:       "/acquiring/merchants/templates",
		Icon:       "file-spreadsheet",
		Permissions: []string{
			perm.MerchantKYBReview,
			perm.MerchantTemplateManage,
			perm.MerchantBatchEdit,
			perm.MerchantView,
		},
		Sort:    30,
		Visible: true,
	},
	{
		Code:        "acquiring.menu.merchant.access",
		ParentCode:  GroupMerchant,
		Name:        "接入安全与收费",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/access",
		Icon:        "key-round",
		Permissions: []string{perm.AccessView},
		Sort:        40,
		Visible:     true,
	},

	// 3. 交易与售后
	{
		Code:     GroupTrade,
		Name:     "交易与售后",
		NodeType: platformclient.MenuNodeTypeGroup,
		Icon:     "arrow-down-left",
		Sort:     30,
		Visible:  true,
	},
	{
		Code:        "acquiring.menu.trade.payin",
		ParentCode:  GroupTrade,
		Name:        "代收订单 (PayIn)",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/trades/payin",
		Icon:        "arrow-down-left",
		Permissions: []string{perm.TradePayinView},
		Sort:        10,
		Visible:     true,
	},
	{
		Code:        "acquiring.menu.trade.payout",
		ParentCode:  GroupTrade,
		Name:        "代付订单 (PayOut)",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/trades/payout",
		Icon:        "arrow-up-right",
		Permissions: []string{perm.TradePayoutView},
		Sort:        20,
		Visible:     true,
	},
	{
		Code:        "acquiring.menu.trade.disputes",
		ParentCode:  GroupTrade,
		Name:        "退款与拒付",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/disputes",
		Icon:        "rotate-ccw",
		Permissions: []string{perm.DisputeView},
		Sort:        30,
		Visible:     true,
	},

	// 4. 财务与清结算
	{
		Code:     GroupFinance,
		Name:     "财务与清结算",
		NodeType: platformclient.MenuNodeTypeGroup,
		Icon:     "wallet",
		Sort:     40,
		Visible:  true,
	},
	{
		Code:        "acquiring.menu.finance.accounts",
		ParentCode:  GroupFinance,
		Name:        "托管账户与流水",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/finance/accounts",
		Icon:        "wallet",
		Permissions: []string{perm.FinanceView},
		Sort:        10,
		Visible:     true,
	},
	{
		Code:       "acquiring.menu.finance.operations",
		ParentCode: GroupFinance,
		Name:       "提现、内充与调账",
		NodeType:   platformclient.MenuNodeTypePage,
		Path:       "/acquiring/finance/operations",
		Icon:       "landmark",
		Permissions: []string{
			perm.FinanceView,
			perm.FinanceWithdrawApprove,
			perm.FinanceDepositApprove,
			perm.FinanceAdjustCreate,
		},
		Sort:    20,
		Visible: true,
	},
	{
		Code:       "acquiring.menu.finance.settlement",
		ParentCode: GroupFinance,
		Name:       "清结算、返佣与对账",
		NodeType:   platformclient.MenuNodeTypePage,
		Path:       "/acquiring/finance/settlement",
		Icon:       "scale",
		Permissions: []string{
			perm.FinanceView,
			perm.FinanceCommissionManage,
			perm.FinanceReconcileHandle,
		},
		Sort:    30,
		Visible: true,
	},

	// 5. 渠道与路由
	{
		Code:     GroupChannel,
		Name:     "渠道与路由",
		NodeType: platformclient.MenuNodeTypeGroup,
		Icon:     "layers",
		Sort:     50,
		Visible:  true,
	},
	{
		Code:        "acquiring.menu.channel.list",
		ParentCode:  GroupChannel,
		Name:        "通道列表",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/channels",
		Icon:        "layers",
		Permissions: []string{perm.ChannelView},
		Sort:        10,
		Visible:     true,
	},
	{
		Code:        "acquiring.menu.channel.adapters",
		ParentCode:  GroupChannel,
		Name:        "适配器列表",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/channels/adapters",
		Icon:        "plug",
		Permissions: []string{perm.ChannelView},
		Sort:        20,
		Visible:     true,
	},
	{
		Code:        "acquiring.menu.channel.test",
		ParentCode:  GroupChannel,
		Name:        "通道测试",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/channels/test",
		Icon:        "flask-conical",
		Permissions: []string{perm.ChannelView, perm.ChannelManage},
		Sort:        30,
		Visible:     true,
	},
	{
		Code:        "acquiring.menu.channel.routing",
		ParentCode:  GroupChannel,
		Name:        "通道路由策略",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/channels/routing",
		Icon:        "git-branch",
		Permissions: []string{perm.ChannelView, perm.ChannelRouteManage},
		Sort:        40,
		Visible:     true,
	},
	{
		Code:        "acquiring.menu.channel.circuit",
		ParentCode:  GroupChannel,
		Name:        "通道熔断监控",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/channels/circuit",
		Icon:        "shield-alert",
		Permissions: []string{perm.ChannelView, perm.ChannelRouteManage},
		Sort:        50,
		Visible:     true,
	},
	{
		Code:        "acquiring.menu.channel.cost_audit",
		ParentCode:  GroupChannel,
		Name:        "通道产品成本变更记录",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/channels/cost-audit",
		Icon:        "file-spreadsheet",
		Permissions: []string{perm.ChannelView},
		Sort:        60,
		Visible:     true,
	},
	{
		Code:       "acquiring.menu.channel.ops",
		ParentCode: GroupChannel,
		Name:       "余额、成本与治理",
		NodeType:   platformclient.MenuNodeTypePage,
		Path:       "/acquiring/channels/ops",
		Icon:       "server-cog",
		Permissions: []string{
			perm.ChannelView,
			perm.ChannelManage,
			perm.ChannelPoolManage,
			perm.ChannelBalanceRefresh,
		},
		Sort:    70,
		Visible: true,
	},

	// 6. 风控与运营治理
	{
		Code:     GroupGovernance,
		Name:     "风控与运营治理",
		NodeType: platformclient.MenuNodeTypeGroup,
		Icon:     "shield-alert",
		Sort:     60,
		Visible:  true,
	},
	{
		Code:        "acquiring.menu.governance.risk",
		ParentCode:  GroupGovernance,
		Name:        "风控与监控预警",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/risk",
		Icon:        "shield-alert",
		Permissions: []string{perm.RiskView},
		Sort:        10,
		Visible:     true,
	},
	{
		Code:        "acquiring.menu.governance.notify",
		ParentCode:  GroupGovernance,
		Name:        "回调通知与模拟",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/notify",
		Icon:        "webhook",
		Permissions: []string{perm.NotifyView},
		Sort:        20,
		Visible:     true,
	},
	{
		Code:        "acquiring.menu.governance.im",
		ParentCode:  GroupGovernance,
		Name:        "IM 机器人与告警群",
		NodeType:    platformclient.MenuNodeTypePage,
		Path:        "/acquiring/im",
		Icon:        "bot",
		Permissions: []string{perm.IMView},
		Sort:        30,
		Visible:     true,
	},
}

// Validate 对菜单目录执行 fail-fast 不变量检查，防止脏数据推送到 platform_admin：
//   - 目录非空且每个菜单编码以 acquiring.menu. 开头、全局唯一、名称非空；
//   - group 节点不能带 Path，page 节点必须挂载在已存在的 group 下且 Path 以 /acquiring/ 开头且唯一；
//   - 所有关联权限码必须在 perm.Catalog 中已登记，杜绝幽灵权限码导致菜单永久不可见。
func Validate(items []platformclient.MenuItem) error {
	if len(items) == 0 {
		return fmt.Errorf("menu: catalog must not be empty")
	}

	groups := make(map[string]struct{})
	seenCode := make(map[string]struct{}, len(items))
	seenPath := make(map[string]struct{}, len(items))

	for _, item := range items {
		if !strings.HasPrefix(item.Code, CodePrefix) {
			return fmt.Errorf("menu: code %q must start with %q", item.Code, CodePrefix)
		}
		if strings.TrimSpace(item.Name) == "" {
			return fmt.Errorf("menu: code %q must have non-empty Name", item.Code)
		}
		if _, dup := seenCode[item.Code]; dup {
			return fmt.Errorf("menu: duplicate code %q", item.Code)
		}
		seenCode[item.Code] = struct{}{}

		switch item.NodeType {
		case platformclient.MenuNodeTypeGroup:
			if item.Path != "" {
				return fmt.Errorf("menu: group %q must not declare Path %q", item.Code, item.Path)
			}
			groups[item.Code] = struct{}{}
		case platformclient.MenuNodeTypePage:
			if !strings.HasPrefix(item.Path, PathPrefix) {
				return fmt.Errorf("menu: page %q path %q must start with %q", item.Code, item.Path, PathPrefix)
			}
			if _, dup := seenPath[item.Path]; dup {
				return fmt.Errorf("menu: duplicate path %q", item.Path)
			}
			seenPath[item.Path] = struct{}{}
		default:
			return fmt.Errorf("menu: code %q has unsupported node_type %q", item.Code, item.NodeType)
		}

		for _, p := range item.Permissions {
			if !perm.IsRegistered(p) {
				return fmt.Errorf("menu: code %q references unregistered permission %q", item.Code, p)
			}
		}
	}

	// 二次遍历校验父级引用关系，允许分组与页面按任意顺序声明
	for _, item := range items {
		if item.NodeType == platformclient.MenuNodeTypeGroup {
			if item.ParentCode != "" {
				if item.ParentCode == item.Code {
					return fmt.Errorf("menu: group %q cannot reference itself as parent", item.Code)
				}
				if _, ok := groups[item.ParentCode]; !ok {
					return fmt.Errorf("menu: group %q references unknown parent group %q", item.Code, item.ParentCode)
				}
			}
			continue
		}
		if item.ParentCode == "" {
			return fmt.Errorf("menu: page %q must declare ParentCode", item.Code)
		}
		if _, ok := groups[item.ParentCode]; !ok {
			return fmt.Errorf("menu: page %q references unknown parent group %q", item.Code, item.ParentCode)
		}
	}
	return nil
}

// FilterForUser 根据管理员是否为超管及其权限集合裁剪可见菜单，并自动剔除旗下无可见页面的空分组。
func FilterForUser(items []platformclient.MenuItem, isSuper bool, perms map[string]struct{}) []platformclient.MenuItem {
	allowedPages := make([]platformclient.MenuItem, 0, len(items))
	activeGroups := make(map[string]struct{})

	for _, item := range items {
		if !item.Visible || item.NodeType != platformclient.MenuNodeTypePage {
			continue
		}
		if !canAccess(item.Permissions, isSuper, perms) {
			continue
		}
		allowedPages = append(allowedPages, cloneMenuItem(item))
		activeGroups[item.ParentCode] = struct{}{}
	}

	// 保持原顺序输出仍包含可见页面的分组及对应页面
	out := make([]platformclient.MenuItem, 0, len(activeGroups)+len(allowedPages))
	allowedPageSet := make(map[string]platformclient.MenuItem, len(allowedPages))
	for _, p := range allowedPages {
		allowedPageSet[p.Code] = p
	}
	for _, item := range items {
		if !item.Visible {
			continue
		}
		if item.NodeType == platformclient.MenuNodeTypeGroup {
			if _, ok := activeGroups[item.Code]; ok {
				out = append(out, cloneMenuItem(item))
			}
			continue
		}
		if p, ok := allowedPageSet[item.Code]; ok {
			out = append(out, p)
		}
	}
	return out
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

func cloneMenuItem(in platformclient.MenuItem) platformclient.MenuItem {
	cp := in
	if len(in.Permissions) > 0 {
		cp.Permissions = append([]string(nil), in.Permissions...)
	}
	return cp
}
