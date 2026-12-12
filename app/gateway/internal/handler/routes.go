// Package handler 实现商户 OpenAPI 网关的路由注册与代收/代付入口转发。
package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/pathvar"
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
		{Method: http.MethodPost, Path: "/api/v1/payin/orders/close", Handler: trace.Middleware(svcCtx.PayinAuth(closePayinHandler(svcCtx)))},
		{Method: http.MethodPost, Path: "/api/v1/payin/orders/capture", Handler: trace.Middleware(svcCtx.PayinAuth(capturePayinHandler(svcCtx)))},
		{Method: http.MethodPost, Path: "/api/v1/payin/orders/void", Handler: trace.Middleware(svcCtx.PayinAuth(voidPayinHandler(svcCtx)))},
		{Method: http.MethodPost, Path: "/api/v1/payin/refunds", Handler: trace.Middleware(svcCtx.PayinAuth(createPayinRefundHandler(svcCtx)))},
		{Method: http.MethodGet, Path: "/api/v1/payin/refunds/query", Handler: trace.Middleware(svcCtx.PayinAuth(queryPayinRefundHandler(svcCtx)))},

		// 托管收银台只读会话查询（面向 web/checkout 消费者端，最小白名单字段，绝不暴露敏感数据）
		{Method: http.MethodGet, Path: "/api/v1/checkout/sessions/:order_no", Handler: trace.Middleware(getCheckoutSessionHandler(svcCtx))},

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

// resolveMerchantPayinOrderNo 校验并返回归属于当前鉴权商户的平台代收单号（支持 order_no 或 merchant_order_no），
// 从入口层彻底杜绝跨商户越权关单、请款、撤销或退款。
func resolveMerchantPayinOrderNo(r *http.Request, svcCtx *svc.ServiceContext, orderNo, merchantOrderNo string) (string, uint64, error) {
	var merchantID uint64
	if ac, ok := auth.FromContext(r.Context()); ok && ac.MerchantID > 0 {
		merchantID = ac.MerchantID
	}
	orderNo = strings.TrimSpace(orderNo)
	merchantOrderNo = strings.TrimSpace(merchantOrderNo)
	if orderNo == "" && merchantOrderNo == "" {
		return "", merchantID, status.Error(codes.InvalidArgument, "order_no or merchant_order_no is required")
	}
	getResp, err := svcCtx.PayinRpc.GetPayinOrder(r.Context(), &payinpb.GetPayinOrderReq{
		OrderNo:         orderNo,
		MerchantId:      merchantID,
		MerchantOrderNo: merchantOrderNo,
	})
	if err != nil {
		return "", merchantID, err
	}
	if getResp == nil || getResp.Order == nil {
		return "", merchantID, status.Error(codes.NotFound, "payin order not found")
	}
	return getResp.Order.OrderNo, merchantID, nil
}

// closePayinHandler 商户主动关闭未支付代收订单（POST /api/v1/payin/orders/close）。
func closePayinHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			OrderNo         string `json:"order_no"`
			MerchantOrderNo string `json:"merchant_order_no"`
			Reason          string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid close payin request body"))
			return
		}
		orderNo, _, err := resolveMerchantPayinOrderNo(r, svcCtx, body.OrderNo, body.MerchantOrderNo)
		if err != nil {
			writeGRPCError(w, r, "close payin order failed", err)
			return
		}
		resp, err := svcCtx.PayinRpc.ClosePayinOrder(r.Context(), &payinpb.ClosePayinOrderReq{
			TraceId: trace.FromContext(r.Context()),
			OrderNo: orderNo,
			Reason:  strings.TrimSpace(body.Reason),
		})
		if err != nil {
			writeGRPCError(w, r, "close payin order failed", err)
			return
		}
		writeJSON(w, http.StatusOK, &merchantdto.ClosePayinResp{
			Closed:        resp.Closed,
			CurrentStatus: resp.CurrentStatus,
		})
	}
}

// capturePayinHandler 商户对已预授权订单发起全额或部分请款（POST /api/v1/payin/orders/capture）。
func capturePayinHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			OrderNo         string `json:"order_no"`
			MerchantOrderNo string `json:"merchant_order_no"`
			CaptureAmount   string `json:"capture_amount"`
			IdempotentKey   string `json:"idempotent_key"`
			Remark          string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid capture payin request body"))
			return
		}
		orderNo, merchantID, err := resolveMerchantPayinOrderNo(r, svcCtx, body.OrderNo, body.MerchantOrderNo)
		if err != nil {
			writeGRPCError(w, r, "capture payin order failed", err)
			return
		}
		resp, err := svcCtx.PayinRpc.CapturePayinOrder(r.Context(), &payinpb.CapturePayinOrderReq{
			TraceId:       trace.FromContext(r.Context()),
			OrderNo:       orderNo,
			MerchantId:    merchantID,
			CaptureAmount: strings.TrimSpace(body.CaptureAmount),
			IdempotentKey: strings.TrimSpace(body.IdempotentKey),
			Remark:        strings.TrimSpace(body.Remark),
			OperatorType:  4, // 4: 商户 API
		})
		if err != nil {
			writeGRPCError(w, r, "capture payin order failed", err)
			return
		}
		writeJSON(w, http.StatusOK, &merchantdto.CapturePayinResp{
			Captured:       resp.Captured,
			CapturedAmount: resp.CapturedAmount,
			Order:          merchantdto.FromPayinOrder(resp.Order),
		})
	}
}

// voidPayinHandler 商户撤销未请款的国际卡预授权订单（POST /api/v1/payin/orders/void）。
func voidPayinHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			OrderNo         string `json:"order_no"`
			MerchantOrderNo string `json:"merchant_order_no"`
			Reason          string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid void payin request body"))
			return
		}
		orderNo, merchantID, err := resolveMerchantPayinOrderNo(r, svcCtx, body.OrderNo, body.MerchantOrderNo)
		if err != nil {
			writeGRPCError(w, r, "void payin order failed", err)
			return
		}
		resp, err := svcCtx.PayinRpc.VoidPayinOrder(r.Context(), &payinpb.VoidPayinOrderReq{
			TraceId:      trace.FromContext(r.Context()),
			OrderNo:      orderNo,
			MerchantId:   merchantID,
			Reason:       strings.TrimSpace(body.Reason),
			OperatorType: 4, // 4: 商户 API
		})
		if err != nil {
			writeGRPCError(w, r, "void payin order failed", err)
			return
		}
		writeJSON(w, http.StatusOK, &merchantdto.VoidPayinResp{
			Voided: resp.Voided,
			Order:  merchantdto.FromPayinOrder(resp.Order),
		})
	}
}

// createPayinRefundHandler 商户发起代收全额或部分退款（POST /api/v1/payin/refunds）。
func createPayinRefundHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			OrderNo          string `json:"order_no"`
			MerchantOrderNo  string `json:"merchant_order_no"`
			MerchantRefundNo string `json:"merchant_refund_no"`
			IdempotentKey    string `json:"idempotent_key"`
			RefundAmount     string `json:"refund_amount"`
			ReasonType       int32  `json:"reason_type"`
			ReasonDetail     string `json:"reason_detail"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid refund request body"))
			return
		}
		orderNo, merchantID, err := resolveMerchantPayinOrderNo(r, svcCtx, body.OrderNo, body.MerchantOrderNo)
		if err != nil {
			writeGRPCError(w, r, "create payin refund failed", err)
			return
		}
		idemKey := strings.TrimSpace(body.IdempotentKey)
		if idemKey == "" && strings.TrimSpace(body.MerchantRefundNo) != "" {
			idemKey = "MREF:" + strings.TrimSpace(body.MerchantRefundNo)
			if merchantID > 0 {
				idemKey = "MREF:" + orderNo + ":" + strings.TrimSpace(body.MerchantRefundNo)
			}
		}
		reasonType := body.ReasonType
		if reasonType <= 0 {
			reasonType = 3 // 默认 3: 商户与消费者协商退款
		}
		resp, err := svcCtx.PayinRpc.CreateRefund(r.Context(), &payinpb.CreateRefundReq{
			TraceId:          trace.FromContext(r.Context()),
			IdempotentKey:    idemKey,
			OrderNo:          orderNo,
			RefundAmount:     strings.TrimSpace(body.RefundAmount),
			ReasonType:       reasonType,
			ReasonDetail:     strings.TrimSpace(body.ReasonDetail),
			OperatorType:     3, // 3: 商户发起
			MerchantRefundNo: strings.TrimSpace(body.MerchantRefundNo),
		})
		if err != nil {
			writeGRPCError(w, r, "create payin refund failed", err)
			return
		}
		writeJSON(w, http.StatusOK, &merchantdto.CreateRefundResp{
			RefundNo:     resp.RefundNo,
			Status:       resp.Status,
			DeductStatus: resp.DeductStatus,
			RefundFee:    resp.RefundFee,
		})
	}
}

// queryPayinRefundHandler 商户按退款单号或原代收单号查询退款记录（GET /api/v1/payin/refunds/query）。
func queryPayinRefundHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		req := &payinpb.ListPayinRefundsReq{
			Page:     1,
			PageSize: 50,
			RefundNo: strings.TrimSpace(q.Get("refund_no")),
			OrderNo:  strings.TrimSpace(q.Get("order_no")),
		}
		if ac, ok := auth.FromContext(r.Context()); ok && ac.MerchantID > 0 {
			req.MerchantId = ac.MerchantID
		}
		if req.RefundNo == "" && req.OrderNo == "" {
			errx.WriteError(w, r, errx.BadRequest("refund_no or order_no is required"))
			return
		}
		resp, err := svcCtx.PayinRpc.ListPayinRefunds(r.Context(), req)
		if err != nil {
			writeGRPCError(w, r, "query payin refunds failed", err)
			return
		}
		writeJSON(w, http.StatusOK, merchantdto.FromPayinRefundList(resp.Total, resp.Items))
	}
}

// getCheckoutSessionHandler 为 web/checkout 托管收银台提供只读最小白名单订单摘要（GET /api/v1/checkout/sessions/:order_no）。
func getCheckoutSessionHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		if orderNo == "" {
			orderNo = strings.TrimSpace(r.URL.Query().Get("order_no"))
		}
		if orderNo == "" {
			errx.WriteError(w, r, errx.BadRequest("order_no is required"))
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		resp, err := svcCtx.PayinRpc.GetCheckoutSession(r.Context(), &payinpb.GetCheckoutSessionReq{
			OrderNo: orderNo,
		})
		if err != nil {
			writeGRPCError(w, r, "get checkout session failed", err)
			return
		}
		writeJSON(w, http.StatusOK, merchantdto.FromCheckoutSession(resp))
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
