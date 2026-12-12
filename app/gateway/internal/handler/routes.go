// Package handler 实现商户 OpenAPI 网关的路由注册与代收/代付入口转发。
package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/zeromicro/go-zero/rest"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/gateway/auth"
	"trade_go/app/gateway/internal/svc"
	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/errx"
	"trade_go/pkg/merchantdto"
	"trade_go/pkg/trace"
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

// createPayinHandler 接收商户代收下单请求，强制使用鉴权上下文覆盖商户 ID/AppID 防越权并透传 TraceID/T1 至 payin-rpc。
func createPayinHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req payinpb.CreatePayinOrderReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid payin request body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		req.T1UnixMs = time.Now().UTC().UnixMilli()
		if req.OrderFrom == 0 {
			req.OrderFrom = 1 // 1: API 网关
		}
		if ac, ok := auth.FromContext(r.Context()); ok {
			if ac.MerchantID > 0 {
				req.MerchantId = ac.MerchantID
				req.MerchantNo = ac.MerchantNo
				req.AppId = ac.AppID
				req.GroupIds = ac.GroupIDs
				req.AgentChain = ac.AgentChain
			}
			if req.ClientIp == "" {
				req.ClientIp = ac.ClientIP
			}
		}
		resp, err := svcCtx.PayinRpc.CreatePayinOrder(r.Context(), &req)
		if err != nil {
			writeGRPCError(w, r, "create payin failed", err)
			return
		}
		writeJSON(w, http.StatusOK, &merchantdto.CreatePayinResp{
			Order: merchantdto.FromPayinOrder(resp.Order),
		})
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
			writeGRPCError(w, r, "query payin failed", err)
			return
		}
		writeJSON(w, http.StatusOK, &merchantdto.GetPayinResp{
			Order: merchantdto.FromPayinOrder(resp.Order),
		})
	}
}

// createPayoutHandler 接收商户代付下单请求，强制使用鉴权上下文覆盖商户 ID/AppID 防越权并透传 TraceID/T1 至 payout-rpc。
func createPayoutHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req payoutpb.CreatePayoutOrderReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid payout request body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		req.T1UnixMs = time.Now().UTC().UnixMilli()
		if req.OrderFrom == 0 {
			req.OrderFrom = 1 // 1: API 网关
		}
		if ac, ok := auth.FromContext(r.Context()); ok {
			if ac.MerchantID > 0 {
				req.MerchantId = ac.MerchantID
				req.MerchantNo = ac.MerchantNo
				req.AppId = ac.AppID
				req.GroupIds = ac.GroupIDs
				req.AgentChain = ac.AgentChain
			}
			if req.ClientIp == "" {
				req.ClientIp = ac.ClientIP
			}
		}
		resp, err := svcCtx.PayoutRpc.CreatePayoutOrder(r.Context(), &req)
		if err != nil {
			writeGRPCError(w, r, "create payout failed", err)
			return
		}
		writeJSON(w, http.StatusOK, &merchantdto.CreatePayoutResp{
			Order:          merchantdto.FromPayoutOrder(resp.Order),
			RequireConfirm: resp.RequireConfirm,
			ConfirmNo:      resp.ConfirmNo,
		})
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
			writeGRPCError(w, r, "query payout failed", err)
			return
		}
		writeJSON(w, http.StatusOK, &merchantdto.GetPayoutResp{
			Order: merchantdto.FromPayoutOrder(resp.Order),
		})
	}
}

// writeGRPCError 将下游领域 RPC 的标准 gRPC 错误码映射为语义准确的商户 OpenAPI HTTP 状态码。
func writeGRPCError(w http.ResponseWriter, r *http.Request, fallbackMsg string, err error) {
	st, ok := status.FromError(err)
	if !ok {
		errx.WriteError(w, r, errx.Internal(fallbackMsg, err))
		return
	}
	switch st.Code() {
	case codes.InvalidArgument, codes.FailedPrecondition, codes.AlreadyExists:
		errx.WriteError(w, r, errx.BadRequest(st.Message()))
	case codes.PermissionDenied:
		errx.WriteError(w, r, errx.Forbidden(st.Message()))
	case codes.NotFound:
		errx.WriteError(w, r, errx.NotFound(st.Message()))
	default:
		errx.WriteError(w, r, errx.Internal(fallbackMsg, err))
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
