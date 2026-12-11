package adminapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"trade_go/app/admin_api/handler"
	"trade_go/app/admin_api/menu"
	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/health"
	"trade_go/pkg/platformclient"
)

// TestMenuCatalogIntegrity 校验收单菜单权威目录（menu.Catalog）满足全部不变量：
// 通过 Validate 校验、所有权限码均已注册、包含 6 个一级分组与 22 个页面路由。
func TestMenuCatalogIntegrity(t *testing.T) {
	if err := menu.Validate(menu.Catalog); err != nil {
		t.Fatalf("official menu catalog failed validation: %v", err)
	}

	var groups, pages int
	for _, item := range menu.Catalog {
		switch item.NodeType {
		case platformclient.MenuNodeTypeGroup:
			groups++
		case platformclient.MenuNodeTypePage:
			pages++
		}
	}
	if groups != 6 || pages != 22 {
		t.Fatalf("expected 6 groups and 22 pages, got %d groups and %d pages", groups, pages)
	}
}

// TestMenuValidateFailFastGuards 验证菜单目录校验器能够拦截非法编码前缀、幽灵权限码、
// 分组误填路径、页面缺失父分组或重复路径等高危误配。
func TestMenuValidateFailFastGuards(t *testing.T) {
	cases := []struct {
		name  string
		items []platformclient.MenuItem
	}{
		{name: "empty", items: nil},
		{
			name: "bad code prefix",
			items: []platformclient.MenuItem{
				{Code: "other.group", Name: "非法前缀", NodeType: platformclient.MenuNodeTypeGroup, Visible: true},
			},
		},
		{
			name: "group with path",
			items: []platformclient.MenuItem{
				{Code: "acquiring.menu.g1", Name: "分组", NodeType: platformclient.MenuNodeTypeGroup, Path: "/acquiring/bad", Visible: true},
			},
		},
		{
			name: "page unknown parent",
			items: []platformclient.MenuItem{
				{Code: "acquiring.menu.p1", ParentCode: "acquiring.menu.missing", Name: "页面", NodeType: platformclient.MenuNodeTypePage, Path: "/acquiring/p1", Visible: true},
			},
		},
		{
			name: "page bad path prefix",
			items: []platformclient.MenuItem{
				{Code: "acquiring.menu.g1", Name: "分组", NodeType: platformclient.MenuNodeTypeGroup, Visible: true},
				{Code: "acquiring.menu.p1", ParentCode: "acquiring.menu.g1", Name: "页面", NodeType: platformclient.MenuNodeTypePage, Path: "/channels", Visible: true},
			},
		},
		{
			name: "duplicate page path",
			items: []platformclient.MenuItem{
				{Code: "acquiring.menu.g1", Name: "分组", NodeType: platformclient.MenuNodeTypeGroup, Visible: true},
				{Code: "acquiring.menu.p1", ParentCode: "acquiring.menu.g1", Name: "页面1", NodeType: platformclient.MenuNodeTypePage, Path: "/acquiring/dup", Visible: true},
				{Code: "acquiring.menu.p2", ParentCode: "acquiring.menu.g1", Name: "页面2", NodeType: platformclient.MenuNodeTypePage, Path: "/acquiring/dup", Visible: true},
			},
		},
		{
			name: "unregistered permission",
			items: []platformclient.MenuItem{
				{Code: "acquiring.menu.g1", Name: "分组", NodeType: platformclient.MenuNodeTypeGroup, Visible: true},
				{Code: "acquiring.menu.p1", ParentCode: "acquiring.menu.g1", Name: "页面", NodeType: platformclient.MenuNodeTypePage, Path: "/acquiring/p1", Permissions: []string{"acquiring.ghost.view"}, Visible: true},
			},
		},
	}

	for _, tc := range cases {
		if err := menu.Validate(tc.items); err == nil {
			t.Fatalf("case %q: expected Validate to fail, got nil", tc.name)
		}
	}
}

// TestFilterForUser 验证超管可见全量菜单，普通管理员仅可见授权页面及非空父分组，空分组自动裁剪。
func TestFilterForUser(t *testing.T) {
	all := menu.FilterForUser(menu.Catalog, true, nil)
	if len(all) != len(menu.Catalog) {
		t.Fatalf("super admin expected %d menu items, got %d", len(menu.Catalog), len(all))
	}

	channelOnly := menu.FilterForUser(menu.Catalog, false, map[string]struct{}{
		perm.ChannelView: {},
	})
	// 应包含：overview 分组 + 运营总览(无权限限制) + channel 分组 + 7 个通道页面 = 10 条
	if len(channelOnly) != 10 {
		t.Fatalf("channel-only admin expected 10 menu items, got %d: %+v", len(channelOnly), channelOnly)
	}
	for _, item := range channelOnly {
		if item.Code == menu.GroupFinance || item.Code == menu.GroupTrade || item.Code == menu.GroupMerchant || item.Code == menu.GroupGovernance {
			t.Fatalf("empty group %q should be pruned for channel-only admin", item.Code)
		}
	}
}

// TestMenusEndpoint 验证 GET /v1/menus 按当前管理员权限返回过滤后的菜单 JSON。
func TestMenusEndpoint(t *testing.T) {
	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
	}
	specs := handler.BuildRouteSpecs(svcCtx)
	var menusHandler http.HandlerFunc
	for _, sp := range specs {
		if sp.Method == http.MethodGet && sp.Path == "/v1/menus" {
			menusHandler = sp.Handler
			break
		}
	}
	if menusHandler == nil {
		t.Fatal("GET /v1/menus route not registered")
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/menus", nil)
	ctx := adminauth.WithAdminContext(req.Context(), &adminauth.AdminContext{
		BizDomain:   "acquiring",
		AccountID:   10002,
		LoginName:   "ops_channel",
		IsSuper:     false,
		Permissions: map[string]struct{}{perm.ChannelView: {}},
	})
	rec := httptest.NewRecorder()
	menusHandler(rec, req.WithContext(ctx))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		BizDomain string                    `json:"biz_domain"`
		Items     []platformclient.MenuItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}
	if resp.BizDomain != "acquiring" || len(resp.Items) != 10 {
		t.Fatalf("unexpected /v1/menus payload: biz_domain=%q count=%d", resp.BizDomain, len(resp.Items))
	}
}
