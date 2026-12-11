package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/zeromicro/go-zero/rest/pathvar"

	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
	"trade_go/pkg/trace"
)

// tradeRoutes 声明代收、代付与售后交易域后台路由，并合并接入安全与收费配置路由（accessRoutes）。
func tradeRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	specs := []RouteSpec{
		// 代收订单查询、轨迹、主动补单与人工关单
		{Method: http.MethodGet, Path: "/v1/payin/orders", Auth: AuthPerm, Perms: []string{perm.TradePayinView}, Handler: listPayinOrdersHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payin/orders/:order_no", Auth: AuthPerm, Perms: []string{perm.TradePayinView}, Handler: getPayinOrderHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payin/orders/:order_no/logs", Auth: AuthPerm, Perms: []string{perm.TradePayinView}, Handler: listPayinOrderLogsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payin/orders/:order_no/sync", Auth: AuthPerm, Perms: []string{perm.TradePayinSync}, Handler: syncPayinOrderHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payin/orders/:order_no/close", Auth: AuthPerm, Perms: []string{perm.TradePayinSync}, Handler: closePayinOrderHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payin/create-fails", Auth: AuthPerm, Perms: []string{perm.TradePayinView}, Handler: listPayinCreateFailsHandler(svcCtx)},

		// 代收退款查询与发起
		{Method: http.MethodGet, Path: "/v1/payin/refunds", Auth: AuthPerm, Perms: []string{perm.DisputeView}, Handler: listPayinRefundsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payin/refunds", Auth: AuthPerm, Perms: []string{perm.DisputeRefundOperate}, Handler: createPayinRefundHandler(svcCtx)},

		// 代付订单、轨迹、补单、撤单、二次确认审批与部分成功人工退回
		{Method: http.MethodGet, Path: "/v1/payout/orders", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: listPayoutOrdersHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payout/orders/:order_no", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: getPayoutOrderHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payout/orders/:order_no/logs", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: listPayoutOrderLogsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payout/orders/:order_no/sync", Auth: AuthPerm, Perms: []string{perm.TradePayoutSync}, Handler: syncPayoutOrderHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payout/orders/:order_no/cancel", Auth: AuthPerm, Perms: []string{perm.TradePayoutSync}, Handler: cancelPayoutOrderHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payout/confirms", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: listPayoutConfirmsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payout/confirms/approve", Auth: AuthPerm, Perms: []string{perm.TradePayoutConfirm}, Handler: approvePayoutConfirmHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payout/partial-refunds", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: listPayoutPartialRefundsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payout/partial-refunds/process", Auth: AuthPerm, Perms: []string{perm.TradePayoutPartialRefund}, Handler: processPayoutPartialRefundHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payout/create-fails", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: listPayoutCreateFailsHandler(svcCtx)},
	}
	specs = append(specs, disputeRoutes(svcCtx)...)
	return append(specs, accessRoutes(svcCtx)...)
}

// listPayinOrdersHandler 分页查询代收订单列表（GET /v1/payin/orders）。
func listPayinOrdersHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayinRpc.ListPayinOrders(r.Context(), &payinpb.ListPayinOrdersReq{
			Page:            parseInt64(q.Get("page"), 1),
			PageSize:        parseInt64(q.Get("page_size"), 20),
			MerchantId:      uint64(parseInt64(q.Get("merchant_id"), 0)),
			ChannelCode:     q.Get("channel_code"),
			Currency:        q.Get("currency"),
			Status:          int32(parseInt64(q.Get("status"), 0)),
			OrderNo:         q.Get("order_no"),
			MerchantOrderNo: q.Get("merchant_order_no"),
			MethodCode:      q.Get("method_code"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list payin orders", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// getPayinOrderHandler 查询单笔代收订单详情（GET /v1/payin/orders/:order_no）。
func getPayinOrderHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		resp, err := svcCtx.PayinRpc.GetPayinOrder(r.Context(), &payinpb.GetPayinOrderReq{OrderNo: orderNo})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to get payin order", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayinOrderLogsHandler 查询单笔代收订单状态流转轨迹（GET /v1/payin/orders/:order_no/logs）。
func listPayinOrderLogsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		resp, err := svcCtx.PayinRpc.ListPayinOrderLogs(r.Context(), &payinpb.ListPayinOrderLogsReq{
			OrderNo:  orderNo,
			Page:     parseInt64(q.Get("page"), 1),
			PageSize: parseInt64(q.Get("page_size"), 50),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list payin order logs", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// syncPayinOrderHandler 运营手动向上游查单补单（POST /v1/payin/orders/:order_no/sync）。
func syncPayinOrderHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		resp, err := svcCtx.PayinRpc.SyncPayinOrder(r.Context(), &payinpb.SyncPayinOrderReq{
			TraceId:     trace.FromContext(r.Context()),
			OrderNo:     orderNo,
			TriggerType: 3, // 3: 运营人工同步
			OperatorId:  ac.AccountID,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to sync payin order", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// closePayinOrderHandler 运营人工关闭未支付订单（POST /v1/payin/orders/:order_no/close）。
func closePayinOrderHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		var body struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		resp, err := svcCtx.PayinRpc.ClosePayinOrder(r.Context(), &payinpb.ClosePayinOrderReq{
			TraceId:    trace.FromContext(r.Context()),
			OrderNo:    orderNo,
			Reason:     body.Reason,
			OperatorId: ac.AccountID,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to close payin order", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayinCreateFailsHandler 分页查询代收下单失败排查记录（GET /v1/payin/create-fails）。
func listPayinCreateFailsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayinRpc.ListPayinCreateFails(r.Context(), &payinpb.ListPayinCreateFailsReq{
			Page:            parseInt64(q.Get("page"), 1),
			PageSize:        parseInt64(q.Get("page_size"), 20),
			MerchantId:      uint64(parseInt64(q.Get("merchant_id"), 0)),
			MerchantOrderNo: q.Get("merchant_order_no"),
			ChannelCode:     q.Get("channel_code"),
			FailStage:       int32(parseInt64(q.Get("fail_stage"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list payin create fails", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayinRefundsHandler 分页查询代收退款记录（GET /v1/payin/refunds）。
func listPayinRefundsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayinRpc.ListPayinRefunds(r.Context(), &payinpb.ListPayinRefundsReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			MerchantId: uint64(parseInt64(q.Get("merchant_id"), 0)),
			OrderNo:    q.Get("order_no"),
			RefundNo:   q.Get("refund_no"),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list payin refunds", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// createPayinRefundHandler 运营发起代收全额或部分退款（POST /v1/payin/refunds）。
func createPayinRefundHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var req payinpb.CreateRefundReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid refund request body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		req.OperatorId = ac.AccountID
		req.OperatorType = 2 // 2: 运营人工
		resp, err := svcCtx.PayinRpc.CreateRefund(r.Context(), &req)
		if err != nil {
			writeTradeRPCError(w, r, "failed to create payin refund", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayoutOrdersHandler 分页查询代付订单列表（GET /v1/payout/orders）。
func listPayoutOrdersHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayoutRpc.ListPayoutOrders(r.Context(), &payoutpb.ListPayoutOrdersReq{
			Page:        parseInt64(q.Get("page"), 1),
			PageSize:    parseInt64(q.Get("page_size"), 20),
			MerchantId:  uint64(parseInt64(q.Get("merchant_id"), 0)),
			ChannelCode: q.Get("channel_code"),
			Currency:    q.Get("currency"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
			OrderNo:     q.Get("order_no"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list payout orders", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
