package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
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
		{Method: http.MethodPost, Path: "/v1/payin/orders/:order_no/capture", Auth: AuthPerm, Perms: []string{perm.TradePayinSync}, Handler: capturePayinOrderHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payin/orders/:order_no/void", Auth: AuthPerm, Perms: []string{perm.TradePayinSync}, Handler: voidPayinOrderHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payin/create-fails", Auth: AuthPerm, Perms: []string{perm.TradePayinView}, Handler: listPayinCreateFailsHandler(svcCtx)},

		// 代收退款查询、发起与主动查单同步
		{Method: http.MethodGet, Path: "/v1/payin/refunds", Auth: AuthPerm, Perms: []string{perm.DisputeView}, Handler: listPayinRefundsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payin/refunds", Auth: AuthPerm, Perms: []string{perm.DisputeRefundOperate}, Handler: createPayinRefundHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payin/refunds/:refund_no/sync", Auth: AuthPerm, Perms: []string{perm.DisputeRefundOperate}, Handler: syncPayinRefundHandler(svcCtx)},

		// 代付订单、轨迹、补单、撤单、电子回执、二次确认审批与部分成功人工退回
		{Method: http.MethodGet, Path: "/v1/payout/orders", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: listPayoutOrdersHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payout/orders/:order_no", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: getPayoutOrderHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payout/orders/:order_no/logs", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: listPayoutOrderLogsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payout/orders/:order_no/receipt", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: getPayoutReceiptHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payout/orders/:order_no/sync", Auth: AuthPerm, Perms: []string{perm.TradePayoutSync}, Handler: syncPayoutOrderHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payout/orders/:order_no/cancel", Auth: AuthPerm, Perms: []string{perm.TradePayoutSync}, Handler: cancelPayoutOrderHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payout/confirms", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: listPayoutConfirmsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payout/confirms/approve", Auth: AuthPerm, Perms: []string{perm.TradePayoutConfirm}, Handler: approvePayoutConfirmHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payout/confirms/:confirm_no/remind", Auth: AuthPerm, Perms: []string{perm.TradePayoutConfirm}, Handler: remindPayoutConfirmHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payout/policies/:id/release-burst", Auth: AuthPerm, Perms: []string{perm.TradePayoutConfirm}, Handler: releasePayoutBurstHoldHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payout/partial-refunds", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: listPayoutPartialRefundsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payout/partial-refunds/process", Auth: AuthPerm, Perms: []string{perm.TradePayoutPartialRefund}, Handler: processPayoutPartialRefundHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payout/create-fails", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: listPayoutCreateFailsHandler(svcCtx)},
		{Method: http.MethodPut, Path: "/v1/payout/create-fails/:fail_no", Auth: AuthPerm, Perms: []string{perm.TradePayoutSync}, Handler: updatePayoutCreateFailHandler(svcCtx)},

		// 批量代付批次创建、列表、详情与审批/驳回/重算
		{Method: http.MethodGet, Path: "/v1/payout/batches", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: listPayoutBatchesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payout/batches", Auth: AuthPerm, Perms: []string{perm.TradePayoutConfirm}, Handler: createPayoutBatchHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payout/batches/:batch_no", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: getPayoutBatchHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/payout/batches/:batch_no/operate", Auth: AuthPerm, Perms: []string{perm.TradePayoutConfirm}, Handler: operatePayoutBatchHandler(svcCtx)},
	}
	specs = append(specs, disputeRoutes(svcCtx)...)
	return append(specs, accessRoutes(svcCtx)...)
}

// listPayinOrdersHandler 分页查询代收订单列表（GET /v1/payin/orders），所有查询条件均独立传参。
func listPayinOrdersHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		req := &payinpb.ListPayinOrdersReq{
			Page:            parseInt64(q.Get("page"), 1),
			PageSize:        parseInt64(q.Get("page_size"), 20),
			MerchantId:      uint64(parseInt64(q.Get("merchant_id"), 0)),
			ChannelCode:     strings.TrimSpace(q.Get("channel_code")),
			AccountCode:     strings.TrimSpace(q.Get("account_code")),
			Currency:        strings.TrimSpace(q.Get("currency")),
			Status:          int32(parseInt64(q.Get("status"), 0)),
			OrderNo:         strings.TrimSpace(q.Get("order_no")),
			MerchantOrderNo: strings.TrimSpace(q.Get("merchant_order_no")),
			ChannelOrderNo:  strings.TrimSpace(q.Get("channel_order_no")),
			MethodCode:      strings.TrimSpace(q.Get("method_code")),
			TradeMode:       int32(parseInt64(q.Get("trade_mode"), 0)),
			CountryCode:     strings.TrimSpace(q.Get("country_code")),
			MemberId:        strings.TrimSpace(q.Get("member_id")),
			PlatformUserNo:  strings.TrimSpace(q.Get("platform_user_no")),
			ClientIp:        strings.TrimSpace(q.Get("client_ip")),
			PayerName:       strings.TrimSpace(q.Get("payer_name")),
			PayerEmail:      strings.TrimSpace(q.Get("payer_email")),
			StartTime:       strings.TrimSpace(q.Get("start_time")),
			EndTime:         strings.TrimSpace(q.Get("end_time")),
		}
		// 支持逗号分隔多状态组合筛选（如 statuses=2,3 表示支付中/预授权待请款）
		if rawStatuses := strings.TrimSpace(q.Get("statuses")); rawStatuses != "" {
			for _, part := range strings.Split(rawStatuses, ",") {
				if v, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && v > 0 {
					req.Statuses = append(req.Statuses, int32(v))
				}
			}
		}
		// 回调状态与入账状态以 0 作为合法枚举值，仅在前端显式传参时启用过滤
		if rawNotify := strings.TrimSpace(q.Get("notify_status")); rawNotify != "" {
			if v, err := strconv.Atoi(rawNotify); err == nil {
				req.HasNotifyStatus = true
				req.NotifyStatus = int32(v)
			}
		}
		if rawLedger := strings.TrimSpace(q.Get("ledger_status")); rawLedger != "" {
			if v, err := strconv.Atoi(rawLedger); err == nil {
				req.HasLedgerStatus = true
				req.LedgerStatus = int32(v)
			}
		}
		resp, err := svcCtx.PayinRpc.ListPayinOrders(r.Context(), req)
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

// capturePayinOrderHandler 运营对已预授权代收订单执行全额或部分请款（POST /v1/payin/orders/:order_no/capture）。
func capturePayinOrderHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		var body struct {
			CaptureAmount string `json:"capture_amount"`
			IdempotentKey string `json:"idempotent_key"`
			Remark        string `json:"remark"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		resp, err := svcCtx.PayinRpc.CapturePayinOrder(r.Context(), &payinpb.CapturePayinOrderReq{
			TraceId:       trace.FromContext(r.Context()),
			OrderNo:       orderNo,
			CaptureAmount: strings.TrimSpace(body.CaptureAmount),
			IdempotentKey: strings.TrimSpace(body.IdempotentKey),
			Remark:        strings.TrimSpace(body.Remark),
			OperatorType:  3, // 3: 运营人工
			OperatorId:    ac.AccountID,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to capture payin order", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// voidPayinOrderHandler 运营撤销未请款的国际卡预授权订单（POST /v1/payin/orders/:order_no/void）。
func voidPayinOrderHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		var body struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		resp, err := svcCtx.PayinRpc.VoidPayinOrder(r.Context(), &payinpb.VoidPayinOrderReq{
			TraceId:      trace.FromContext(r.Context()),
			OrderNo:      orderNo,
			Reason:       strings.TrimSpace(body.Reason),
			OperatorType: 3, // 3: 运营人工
			OperatorId:   ac.AccountID,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to void payin order", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayinCreateFailsHandler 分页查询代收下单失败排查记录（GET /v1/payin/create-fails）。
func listPayinCreateFailsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		req := &payinpb.ListPayinCreateFailsReq{
			Page:            parseInt64(q.Get("page"), 1),
			PageSize:        parseInt64(q.Get("page_size"), 20),
			FailNo:          strings.TrimSpace(q.Get("fail_no")),
			MerchantId:      uint64(parseInt64(q.Get("merchant_id"), 0)),
			MerchantOrderNo: strings.TrimSpace(q.Get("merchant_order_no")),
			ChannelCode:     strings.TrimSpace(q.Get("channel_code")),
			FailStage:       int32(parseInt64(q.Get("fail_stage"), 0)),
			StdErrorCode:    strings.TrimSpace(q.Get("std_error_code")),
			StartTime:       strings.TrimSpace(q.Get("start_time")),
			EndTime:         strings.TrimSpace(q.Get("end_time")),
		}
		if rawHandle := strings.TrimSpace(q.Get("handle_status")); rawHandle != "" {
			if v, err := strconv.Atoi(rawHandle); err == nil {
				req.HasHandleStatus = true
				req.HandleStatus = int32(v)
			}
		}
		resp, err := svcCtx.PayinRpc.ListPayinCreateFails(r.Context(), req)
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

// syncPayinRefundHandler 运营主动向上游查单同步代收退款终态（POST /v1/payin/refunds/:refund_no/sync）。
func syncPayinRefundHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		refundNo := strings.TrimSpace(pathvar.Vars(r)["refund_no"])
		if refundNo == "" {
			errx.WriteError(w, r, errx.BadRequest("refund_no is required"))
			return
		}
		resp, err := svcCtx.PayinRpc.SyncPayinRefund(r.Context(), &payinpb.SyncPayinRefundReq{
			TraceId:     trace.FromContext(r.Context()),
			RefundNo:    refundNo,
			TriggerType: 3, // 3: 运营人工同步
			OperatorId:  ac.AccountID,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to sync payin refund", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayoutOrdersHandler 分页查询代付订单列表（GET /v1/payout/orders），全部查询维度独立传参。
func listPayoutOrdersHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		req := &payoutpb.ListPayoutOrdersReq{
			Page:            parseInt64(q.Get("page"), 1),
			PageSize:        parseInt64(q.Get("page_size"), 20),
			MerchantId:      uint64(parseInt64(q.Get("merchant_id"), 0)),
			ChannelCode:     strings.TrimSpace(q.Get("channel_code")),
			AccountCode:     strings.TrimSpace(q.Get("account_code")),
			Currency:        strings.TrimSpace(q.Get("currency")),
			Status:          int32(parseInt64(q.Get("status"), 0)),
			OrderNo:         strings.TrimSpace(q.Get("order_no")),
			MerchantOrderNo: strings.TrimSpace(q.Get("merchant_order_no")),
			ChannelOrderNo:  strings.TrimSpace(q.Get("channel_order_no")),
			BatchNo:         strings.TrimSpace(q.Get("batch_no")),
			MethodCode:      strings.TrimSpace(q.Get("method_code")),
			DeductMode:      int32(parseInt64(q.Get("deduct_mode"), 0)),
			MemberId:        strings.TrimSpace(q.Get("member_id")),
			PlatformUserNo:  strings.TrimSpace(q.Get("platform_user_no")),
			PayeeName:       strings.TrimSpace(q.Get("payee_name")),
			PayeeAccount:    strings.TrimSpace(q.Get("payee_account")),
			StartTime:       strings.TrimSpace(q.Get("start_time")),
			EndTime:         strings.TrimSpace(q.Get("end_time")),
		}
		if rawStatuses := strings.TrimSpace(q.Get("statuses")); rawStatuses != "" {
			for _, part := range strings.Split(rawStatuses, ",") {
				if v, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && v > 0 {
					req.Statuses = append(req.Statuses, int32(v))
				}
			}
		}
		if rawNotify := strings.TrimSpace(q.Get("notify_status")); rawNotify != "" {
			if v, err := strconv.Atoi(rawNotify); err == nil {
				req.HasNotifyStatus = true
				req.NotifyStatus = int32(v)
			}
		}
		resp, err := svcCtx.PayoutRpc.ListPayoutOrders(r.Context(), req)
		if err != nil {
			writeTradeRPCError(w, r, "failed to list payout orders", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
