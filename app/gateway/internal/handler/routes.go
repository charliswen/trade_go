// Package handler 实现商户 OpenAPI 网关的路由注册与代收/代付入口转发。
package handler

import (
	"encoding/json"
	"net/http"

	"github.com/zeromicro/go-zero/rest"

	"github.com/charliswen/trade_go/app/gateway/internal/svc"
	payinpb "github.com/charliswen/trade_go/app/payin/rpc/pb"
	payoutpb "github.com/charliswen/trade_go/app/payout/rpc/pb"
	"github.com/charliswen/trade_go/pkg/errx"
	"github.com/charliswen/trade_go/pkg/trace"
)

// RegisterHandlers 注册商户 OpenAPI 路由。
// 安全隔离铁律：代收（Payin）与代付（Payout）必须各自独立校验专属公私钥与 API IP 白名单，严禁混用凭证。
func RegisterHandlers(server *rest.Server, svcCtx *svc.ServiceContext) {
	server.AddRoutes([]rest.Route{
		{Method: http.MethodGet, Path: "/livez", Handler: svcCtx.HealthProbe.LivezHandler},
		{Method: http.MethodGet, Path: "/readyz", Handler: svcCtx.HealthProbe.ReadyzHandler},

		// 代收 OpenAPI（需接入独立代收验签 + 代收 IP 白名单中间件）
		{Method: http.MethodPost, Path: "/api/v1/payin/orders", Handler: trace.Middleware(createPayinHandler(svcCtx))},
		{Method: http.MethodGet, Path: "/api/v1/payin/orders/query", Handler: trace.Middleware(queryPayinHandler(svcCtx))},

		// 代付 OpenAPI（需接入独立代付验签 + 代付 IP 白名单中间件）
		{Method: http.MethodPost, Path: "/api/v1/payout/orders", Handler: trace.Middleware(createPayoutHandler(svcCtx))},
		{Method: http.MethodGet, Path: "/api/v1/payout/orders/query", Handler: trace.Middleware(queryPayoutHandler(svcCtx))},
	})
}

// createPayinHandler 接收商户代收下单请求并透传 TraceID 至 payin-rpc。
func createPayinHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req payinpb.CreatePayinOrderReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid payin request body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		resp, err := svcCtx.PayinRpc.CreatePayinOrder(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("create payin failed", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// queryPayinHandler 按平台订单号或商户订单号查询代收订单状态。
func queryPayinHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := svcCtx.PayinRpc.GetPayinOrder(r.Context(), &payinpb.GetPayinOrderReq{
			OrderNo:         r.URL.Query().Get("order_no"),
			MerchantOrderNo: r.URL.Query().Get("merchant_order_no"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("query payin failed", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// createPayoutHandler 接收商户代付下单请求并透传 TraceID 至 payout-rpc。
func createPayoutHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req payoutpb.CreatePayoutOrderReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid payout request body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		resp, err := svcCtx.PayoutRpc.CreatePayoutOrder(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("create payout failed", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// queryPayoutHandler 按平台订单号或商户订单号查询代付订单状态。
func queryPayoutHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := svcCtx.PayoutRpc.GetPayoutOrder(r.Context(), &payoutpb.GetPayoutOrderReq{
			OrderNo:         r.URL.Query().Get("order_no"),
			MerchantOrderNo: r.URL.Query().Get("merchant_order_no"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("query payout failed", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// writeJSON 输出标准 UTF-8 JSON 响应。
func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
