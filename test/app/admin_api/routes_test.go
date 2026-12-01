package adminapi_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/charliswen/trade_go/app/admin_api/handler"
	"github.com/charliswen/trade_go/app/admin_api/svc"
	"github.com/charliswen/trade_go/pkg/health"
)

// TestRegisteredRouteSpecsValid 验证 admin_api 正式路由表完全满足启动期安全不变量。
func TestRegisteredRouteSpecsValid(t *testing.T) {
	svcCtx := &svc.ServiceContext{
		HealthProbe: health.NewProbe("trade-admin-api-test", time.Second),
	}
	specs := handler.BuildRouteSpecs(svcCtx)
	if err := handler.ValidateRouteSpecs(specs); err != nil {
		t.Fatalf("official route specs failed validation: %v", err)
	}
}

// TestValidateRouteSpecsFailFastGuards 验证路由校验器能够拦截三类高危误配：
// 1. 业务路径误用 AuthProbe 绕过网关鉴权；2. AuthPerm 漏填权限码；3. 引用未在 Catalog 登记的幽灵权限码。
func TestValidateRouteSpecsFailFastGuards(t *testing.T) {
	noop := func(http.ResponseWriter, *http.Request) {}

	if err := handler.ValidateRouteSpecs([]handler.RouteSpec{
		{Method: http.MethodGet, Path: "/v1/secret", Auth: handler.AuthProbe, Handler: noop},
	}); err == nil {
		t.Fatal("expected /v1/* with AuthProbe to fail")
	}

	if err := handler.ValidateRouteSpecs([]handler.RouteSpec{
		{Method: http.MethodPost, Path: "/v1/orders", Auth: handler.AuthPerm, Handler: noop},
	}); err == nil {
		t.Fatal("expected AuthPerm without Perms to fail")
	}

	if err := handler.ValidateRouteSpecs([]handler.RouteSpec{
		{Method: http.MethodPost, Path: "/v1/orders", Auth: handler.AuthPerm, Perms: []string{"acquiring.ghost.nonexistent"}, Handler: noop},
	}); err == nil {
		t.Fatal("expected unregistered permission code to fail")
	}
}
