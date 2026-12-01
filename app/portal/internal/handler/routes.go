// Package handler 实现商户自助门户（portal）的 HTTP 路由注册。
package handler

import (
	"encoding/json"
	"net/http"

	"github.com/zeromicro/go-zero/rest"

	"github.com/charliswen/trade_go/app/portal/internal/svc"
	"github.com/charliswen/trade_go/pkg/trace"
)

// RegisterHandlers 注册商户 Web 门户 BFF 路由（后续承载商户子账号登录、2FA、自助对账与提现接口）。
func RegisterHandlers(server *rest.Server, svcCtx *svc.ServiceContext) {
	server.AddRoutes([]rest.Route{
		{Method: http.MethodGet, Path: "/livez", Handler: svcCtx.HealthProbe.LivezHandler},
		{Method: http.MethodGet, Path: "/readyz", Handler: svcCtx.HealthProbe.ReadyzHandler},
		{
			Method: http.MethodGet,
			Path:   "/portal/v1/ping",
			Handler: trace.Middleware(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":   "ok",
					"service":  "trade-portal",
					"trace_id": trace.FromContext(r.Context()),
				})
			}),
		},
	})
}
