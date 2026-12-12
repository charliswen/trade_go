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

// TestMenuCatalogIntegrity 校验收单菜单权威目录（menu.Catalog）满足 platform_admin 6.5 节全部契约：
// 通过 Validate 校验、所有权限码均已注册、包含 6 个一级分组与 25 个页面项。
func TestMenuCatalogIntegrity(t *testing.T) {
	if err := menu.Validate(menu.Catalog); err != nil {
		t.Fatalf("official menu catalog failed validation: %v", err)
	}
	if len(menu.Catalog) != 6 || menu.CountItems(menu.Catalog) != 25 {
		t.Fatalf("expected 6 groups and 25 items, got %d groups and %d items", len(menu.Catalog), menu.CountItems(menu.Catalog))
	}
}

// TestMenuValidateFailFastGuards 验证菜单校验器能够拦截命名空间越权、宿主路径非法、
// iframe 路径穿越/协议注入、重复路径与幽灵权限码等高危误配。
func TestMenuValidateFailFastGuards(t *testing.T) {
	validItem := platformclient.MenuItem{
		Path:  "/ext/acquiring/test",
		Label: "测试页",
		Src:   "/acquiring/test",
	}

	cases := []struct {
		name   string
		groups []platformclient.MenuGroup
	}{
		{name: "empty", groups: nil},
		{
			name: "bad group namespace",
			groups: []platformclient.MenuGroup{
				{ID: "billing.overview", Label: "越权分组", Items: []platformclient.MenuItem{validItem}},
			},
		},
		{
			name: "empty group items",
			groups: []platformclient.MenuGroup{
				{ID: "acquiring.empty", Label: "空分组"},
			},
		},
		{
			name: "bad host path prefix",
			groups: []platformclient.MenuGroup{
				{ID: "acquiring.g1", Label: "分组", Items: []platformclient.MenuItem{
					{Path: "/acquiring/channels", Label: "缺/ext前缀", Src: "/acquiring/channels"},
				}},
			},
		},
		{
			name: "host path with query",
			groups: []platformclient.MenuGroup{
				{ID: "acquiring.g1", Label: "分组", Items: []platformclient.MenuItem{
					{Path: "/ext/acquiring/channels?tab=1", Label: "含查询串", Src: "/acquiring/channels"},
				}},
			},
		},
		{
			name: "iframe src protocol injection",
			groups: []platformclient.MenuGroup{
				{ID: "acquiring.g1", Label: "分组", Items: []platformclient.MenuItem{
					{Path: "/ext/acquiring/evil", Label: "外链", Src: "https://evil.example/x"},
				}},
			},
		},
		{
			name: "iframe src traversal",
			groups: []platformclient.MenuGroup{
				{ID: "acquiring.g1", Label: "分组", Items: []platformclient.MenuItem{
					{Path: "/ext/acquiring/trav", Label: "穿越", Src: "/acquiring/../secret"},
				}},
			},
		},
		{
			name: "duplicate host path",
			groups: []platformclient.MenuGroup{
				{ID: "acquiring.g1", Label: "分组", Items: []platformclient.MenuItem{
					{Path: "/ext/acquiring/dup", Label: "页1", Src: "/acquiring/dup1"},
					{Path: "/ext/acquiring/dup", Label: "页2", Src: "/acquiring/dup2"},
				}},
			},
		},
		{
			name: "unregistered permission",
			groups: []platformclient.MenuGroup{
				{ID: "acquiring.g1", Label: "分组", Items: []platformclient.MenuItem{
					{Path: "/ext/acquiring/p1", Label: "页面", Src: "/acquiring/p1", Permissions: []string{"acquiring.ghost.view"}},
				}},
			},
		},
	}

	for _, tc := range cases {
		if err := menu.Validate(tc.groups); err == nil {
			t.Fatalf("case %q: expected Validate to fail, got nil", tc.name)
		}
	}
}

// TestFilterForUser 验证超管可见全量菜单分组，普通管理员仅可见授权页面及非空分组，空分组自动裁剪。
func TestFilterForUser(t *testing.T) {
	all := menu.FilterForUser(menu.Catalog, true, nil)
	if len(all) != 6 || menu.CountItems(all) != 25 {
		t.Fatalf("super admin expected 6 groups / 25 items, got %d / %d", len(all), menu.CountItems(all))
	}

	channelOnly := menu.FilterForUser(menu.Catalog, false, map[string]struct{}{
		perm.ChannelView: {},
	})
	// 应仅保留 overview（运营总览 1 项）+ channel（7 项）= 2 个分组、8 个页面
	if len(channelOnly) != 2 || menu.CountItems(channelOnly) != 8 {
		t.Fatalf("channel-only admin expected 2 groups / 8 items, got %d / %d", len(channelOnly), menu.CountItems(channelOnly))
	}
	if channelOnly[0].ID != menu.GroupOverview || channelOnly[1].ID != menu.GroupChannel {
		t.Fatalf("unexpected group order: %+v", channelOnly)
	}
}

// TestMenusEndpoint 验证 GET /v1/menus 按当前管理员权限返回嵌套 groups JSON。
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
		Groups []platformclient.MenuGroup `json:"groups"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}
	if len(resp.Groups) != 2 || menu.CountItems(resp.Groups) != 8 {
		t.Fatalf("unexpected /v1/menus payload: groups=%d items=%d", len(resp.Groups), menu.CountItems(resp.Groups))
	}
}
