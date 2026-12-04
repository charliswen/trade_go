// Package handler 实现商户 OpenAPI 网关的路由注册与代收/代付入口转发。
package handler

import (
	"encoding/json"
	"net/http"

	"github.com/zeromicro/go-zero/rest"

	"github.com/charliswen/trade_go/app/gateway/auth"
	"github.com/charliswen/trade_go/app/gateway/internal/svc"
	payinpb "github.com/charliswen/trade_go/app/payin/rpc/pb"
	payoutpb "github.com/charliswen/trade_go/app/payout/rpc/pb"
	"github.com/charliswen/trade_go/pkg/errx"
	"github.com/charliswen/trade_go/pkg/trace"
)

// RegisterHandlers 注册商户 OpenAPI 路由。
// 安全隔离铁律：代收（Payin）与代付（Payout）各自绑定独立的 PayinAuth / PayoutAuth 中间件，严禁混用密钥与白名单。
func RegisterHandlers(server *rest.Server, svcCtx *svc.ServiceContext) {
	server.AddRoutes([]rest.Route{
		{Method: http.MethodGet, Path: "/livez", Handler: svcCtx.HealthProbe.LivezHandler},
		{Method: http.MethodGet, Path: "/readyz", Handler: svcCtx.HealthProbe.ReadyzHandler},

		// 代收 OpenAPI（独立代收鉴权 + 代收 IP 白名单中间件）
		{Method: http.MethodPost, Path: "/api/v1/payin/orders", Handler: trace.Middleware(svcCtx.PayinAuth(createPayinHandler(svcCtx)))},
		{Method: http.MethodGet, Path: "/api/v1/payin/orders/query", Handler: trace.Middleware(svcCtx.PayinAuth(queryPayinHandler(svcCtx)))},

		// 代付 OpenAPI（独立代付鉴权 + 代付 IP 白名单中间件）
		{Method: http.MethodPost, Path: "/api/v1/payout/orders", Handler: trace.Middleware(svcCtx.PayoutAuth(createPayoutHandler(svcCtx)))},
		{Method: http.MethodGet, Path: "/api/v1/payout/orders/query", Handler: trace.Middleware(svcCtx.PayoutAuth(queryPayoutHandler(svcCtx)))},
	})
}

// createPayinHandler 接收商户代收下单请求，强制使用鉴权上下文覆盖商户 ID/AppID 防越权并透传 TraceID 至 payin-rpc。
func createPayinHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req payinpb.CreatePayinOrderReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid payin request body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		if ac, ok := auth.FromContext(r.Context()); ok {
			if ac.MerchantID > 0 {
				req.MerchantId = ac.MerchantID
				req.AppId = ac.AppID
			}
			if req.ClientIp == "" {
				req.ClientIp = ac.ClientIP
			}
		}
		resp, err := svcCtx.PayinRpc.CreatePayinOrder(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("create payin failed", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// queryPayinHandler 按平台订单号或商户订单号查询代收订单状态，自动绑定鉴权商户 ID 防越权查单。
func queryPayinHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req := &payinpb.GetPayinOrderReq{
			OrderNo:         r.URL.Query().Get("order_no"),
			MerchantOrderNo: r.URL.Query().Get("merchant_order_no"),
		}
		if ac, ok := auth.FromContext(r.Context()); ok && ac.MerchantID > 0 {
			req.MerchantId = ac.MerchantID
		}
		resp, err := svcCtx.PayinRpc.GetPayinOrder(r.Context(), req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("query payin failed", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// createPayoutHandler 接收商户代付下单请求，强制使用鉴权上下文覆盖商户 ID/AppID 防越权并透传 TraceID 至 payout-rpc。
func createPayoutHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req payoutpb.CreatePayoutOrderReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid payout request body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		if ac, ok := auth.FromContext(r.Context()); ok && ac.MerchantID > 0 {
			req.MerchantId = ac.MerchantID
			req.AppId = ac.AppID
		}
		resp, err := svcCtx.PayoutRpc.CreatePayoutOrder(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("create payout failed", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// queryPayoutHandler 按平台订单号或商户订单号查询代付订单状态，自动绑定鉴权商户 ID 防越权查单。
func queryPayoutHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req := &payoutpb.GetPayoutOrderReq{
			OrderNo:         r.URL.Query().Get("order_no"),
			MerchantOrderNo: r.URL.Query().Get("merchant_order_no"),
		}
		if ac, ok := auth.FromContext(r.Context()); ok && ac.MerchantID > 0 {
			req.MerchantId = ac.MerchantID
		}
		resp, err := svcCtx.PayoutRpc.GetPayoutOrder(r.Context(), req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("query payout failed", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
