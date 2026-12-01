// Package handler 实现 admin_api 的声明式路由表、启动期权限防漏检校验及 HTTP 接口处理函数。
package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/zeromicro/go-zero/rest"

	"github.com/charliswen/trade_go/app/admin_api/perm"
	"github.com/charliswen/trade_go/app/admin_api/svc"
	"github.com/charliswen/trade_go/pkg/adminauth"
	"github.com/charliswen/trade_go/pkg/errx"
	"github.com/charliswen/trade_go/pkg/trace"
)

// AuthMode 声明每条 admin_api 路由的鉴权级别，杜绝遗漏鉴权中间件。
type AuthMode int

const (
	// AuthProbe 仅允许用于 /livez 和 /readyz 健康探针，不校验网关签名。
	AuthProbe AuthMode = iota
	// AuthLoginOnly 仅校验 platform_admin 网关签名（已登录管理员即可访问），
	// 适用于 /v1/me、/internal/role-delete-check 以及全局只读下拉字典接口。
	AuthLoginOnly
	// AuthPerm 校验网关签名，且要求管理员为超管或持有 Perms 中的至少一个权限码。
	AuthPerm
)

// RouteSpec 将一条 HTTP 路由与其鉴权模式、所需 acquiring.* 权限码和处理函数绑定。
type RouteSpec struct {
	Method  string           // HTTP 方法
	Path    string           // 路由路径
	Auth    AuthMode         // 鉴权模式
	Perms   []string         // AuthPerm 模式下允许访问的权限码列表（满足其一即可）
	Handler http.HandlerFunc // 业务处理函数
}

// BuildRouteSpecs 返回 admin_api 的完整声明式路由表；新增后台接口必须统一登记于此。
func BuildRouteSpecs(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		// 1. 标准容器健康探针
		{Method: http.MethodGet, Path: "/livez", Auth: AuthProbe, Handler: svcCtx.HealthProbe.LivezHandler},
		{Method: http.MethodGet, Path: "/readyz", Auth: AuthProbe, Handler: svcCtx.HealthProbe.ReadyzHandler},

		// 2. platform_admin 删除角色前的依赖检查回调
		{Method: http.MethodPost, Path: "/internal/role-delete-check", Auth: AuthLoginOnly, Handler: roleDeleteCheckHandler},

		// 3. 当前登录管理员身份与公共下拉字典
		{Method: http.MethodGet, Path: "/v1/me", Auth: AuthLoginOnly, Handler: meHandler},
		{Method: http.MethodGet, Path: "/v1/dictionaries/currencies", Auth: AuthLoginOnly, Handler: listCurrenciesHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/dictionaries/payment-methods", Auth: AuthLoginOnly, Handler: listPaymentMethodsHandler(svcCtx)},

		// 4. 数据看板域
		{Method: http.MethodGet, Path: "/v1/dashboard/ping", Auth: AuthPerm, Perms: []string{perm.DashboardView}, Handler: dashboardPingHandler},

		// 5. 商户管理域（转发至 merchant-rpc）
		{Method: http.MethodGet, Path: "/v1/merchants", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.FinanceView}, Handler: listMerchantsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants", Auth: AuthPerm, Perms: []string{perm.MerchantCreate}, Handler: createMerchantHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/merchants/:id", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.FinanceView}, Handler: getMerchantHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/status", Auth: AuthPerm, Perms: []string{perm.MerchantStatus}, Handler: updateMerchantStatusHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/referrers", Auth: AuthPerm, Perms: []string{perm.MerchantEdit, perm.FinanceCommissionManage}, Handler: bindReferrerHandler(svcCtx)},

		// 6. 通道管理域（转发至 channel-rpc）
		{Method: http.MethodGet, Path: "/v1/channels", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelsHandler(svcCtx)},
	}
}

// ValidateRouteSpecs 在服务启动期与单元测试中执行 fail-fast 安全不变量检查：
//   - 任何 /v1/* 或 /internal/* 路由禁止使用 AuthProbe 绕过网关鉴权；
//   - 任何 AuthPerm 路由必须声明至少 1 个已在 perm.Catalog 中登记的权限码；
//   - 禁止存在重复的 (Method, Path) 路由定义。
func ValidateRouteSpecs(specs []RouteSpec) error {
	seen := make(map[string]struct{}, len(specs))
	for _, sp := range specs {
		if sp.Method == "" || sp.Path == "" {
			return fmt.Errorf("routes: empty method or path in %+v", sp)
		}
		key := sp.Method + " " + sp.Path
		if _, dup := seen[key]; dup {
			return fmt.Errorf("routes: duplicate route %s", key)
		}
		seen[key] = struct{}{}

		if sp.Auth == AuthProbe && (strings.HasPrefix(sp.Path, "/v1/") || strings.HasPrefix(sp.Path, "/internal/")) {
			return fmt.Errorf("routes: business/internal route %s cannot use AuthProbe", key)
		}
		if sp.Auth == AuthPerm {
			if len(sp.Perms) == 0 {
				return fmt.Errorf("routes: AuthPerm route %s must declare at least one permission", key)
			}
			for _, code := range sp.Perms {
				if !perm.IsRegistered(code) {
					return fmt.Errorf("routes: route %s references unregistered permission %q", key, code)
				}
			}
		}
		if sp.Auth != AuthPerm && len(sp.Perms) > 0 {
			return fmt.Errorf("routes: non-AuthPerm route %s should not declare Perms", key)
		}
	}
	return nil
}

// RegisterHandlers 校验所有声明式路由并自动包一层网关验签与权限校验中间件后挂载到 go-zero REST 服务器。
func RegisterHandlers(server *rest.Server, svcCtx *svc.ServiceContext) {
	specs := BuildRouteSpecs(svcCtx)
	if err := ValidateRouteSpecs(specs); err != nil {
		panic(err)
	}

	routes := make([]rest.Route, 0, len(specs))
	for _, sp := range specs {
		h := sp.Handler
		switch sp.Auth {
		case AuthProbe:
			// /livez 与 /readyz 不要求网关鉴权
		case AuthLoginOnly:
			h = svcCtx.GatewayAuth.Middleware(h)
		case AuthPerm:
			h = svcCtx.GatewayAuth.Middleware(adminauth.RequireAnyPermission(sp.Perms...)(h))
		}
		routes = append(routes, rest.Route{
			Method:  sp.Method,
			Path:    sp.Path,
			Handler: h,
		})
	}
	server.AddRoutes(routes)
}

// roleDeleteCheckHandler 响应 platform_admin 删除角色前的占用检查。
// 收单侧审批与鉴权均基于 acquiring.* 权限码而非静态角色 ID，因此默认返回未占用。
func roleDeleteCheckHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RoleID   string `json:"role_id"`
		RoleCode string `json:"role_code"`
		Action   string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errx.WriteError(w, r, errx.BadRequest("invalid role-delete-check payload"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"in_use": false,
		"reason": "",
	})
}

// meHandler 返回当前验签通过的管理员身份信息与收单权限集合，供前端初始化菜单和按钮显隐。
func meHandler(w http.ResponseWriter, r *http.Request) {
	ac, ok := adminauth.FromContext(r.Context())
	if !ok {
		errx.WriteError(w, r, errx.Unauthenticated("admin context missing"))
		return
	}
	perms := make([]string, 0, len(ac.Permissions))
	for p := range ac.Permissions {
		perms = append(perms, p)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"biz_domain":   ac.BizDomain,
		"account_id":   ac.AccountID,
		"login_name":   ac.LoginName,
		"display_name": ac.DisplayName,
		"is_super":     ac.IsSuper,
		"permissions":  perms,
		"client_ip":    ac.ClientIP,
		"trace_id":     trace.FromContext(r.Context()),
	})
}

// dashboardPingHandler 看板连通性探活接口，用于联调验证权限码校验链路。
func dashboardPingHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"service":  "trade-admin-api",
		"trace_id": trace.FromContext(r.Context()),
	})
}

// writeJSON 输出标准 UTF-8 JSON 响应。
func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
