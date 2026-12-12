package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/zeromicro/go-zero/rest/pathvar"

	"trade_go/app/admin_api/svc"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
	"trade_go/pkg/trace"
)

// getPayoutOrderHandler 查询单笔代付订单详情（GET /v1/payout/orders/:order_no）。
func getPayoutOrderHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		resp, err := svcCtx.PayoutRpc.GetPayoutOrder(r.Context(), &payoutpb.GetPayoutOrderReq{OrderNo: orderNo})
		if err != nil {
			writeTradeRPCError(w, r, "failed to get payout order", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayoutOrderLogsHandler 查询单笔代付订单状态流转轨迹（GET /v1/payout/orders/:order_no/logs）。
func listPayoutOrderLogsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		resp, err := svcCtx.PayoutRpc.ListPayoutOrderLogs(r.Context(), &payoutpb.ListPayoutOrderLogsReq{
			OrderNo:  orderNo,
			Page:     parseInt64(q.Get("page"), 1),
			PageSize: parseInt64(q.Get("page_size"), 50),
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to list payout order logs", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// getPayoutReceiptHandler 获取成功/部分成功代付订单的电子出款回执单（GET /v1/payout/orders/:order_no/receipt）。
func getPayoutReceiptHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		if orderNo == "" {
			errx.WriteError(w, r, errx.BadRequest("order_no is required"))
			return
		}
		resp, err := svcCtx.PayoutRpc.GetPayoutReceipt(r.Context(), &payoutpb.GetPayoutReceiptReq{
			TraceId:         trace.FromContext(r.Context()),
			OrderNo:         orderNo,
			Format:          strings.TrimSpace(q.Get("format")),
			Lang:            strings.TrimSpace(q.Get("lang")),
			ShowFee:         strings.EqualFold(q.Get("show_fee"), "true"),
			ShowRemark:      strings.EqualFold(q.Get("show_remark"), "true"),
			UseActualAmount: strings.EqualFold(q.Get("use_actual_amount"), "true"),
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to get payout receipt", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// syncPayoutOrderHandler 运营手动向上游查单同步代付状态（POST /v1/payout/orders/:order_no/sync）。
func syncPayoutOrderHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		resp, err := svcCtx.PayoutRpc.SyncPayoutOrder(r.Context(), &payoutpb.SyncPayoutOrderReq{
			TraceId:     trace.FromContext(r.Context()),
			OrderNo:     orderNo,
			TriggerType: 3,
			OperatorId:  ac.AccountID,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to sync payout order", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// cancelPayoutOrderHandler 运营安全撤单并解冻代付资金（POST /v1/payout/orders/:order_no/cancel）。
func cancelPayoutOrderHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		var body struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		resp, err := svcCtx.PayoutRpc.CancelPayoutOrder(r.Context(), &payoutpb.CancelPayoutOrderReq{
			TraceId:    trace.FromContext(r.Context()),
			OrderNo:    orderNo,
			Reason:     body.Reason,
			OperatorId: ac.AccountID,
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to cancel payout order", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayoutConfirmsHandler 分页查询代付大额/突发二次确认单（GET /v1/payout/confirms）。
func listPayoutConfirmsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayoutRpc.ListPayoutConfirms(r.Context(), &payoutpb.ListPayoutConfirmsReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			MerchantId: uint64(parseInt64(q.Get("merchant_id"), 0)),
			OrderNo:    q.Get("order_no"),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to list payout confirms", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// approvePayoutConfirmHandler 运营审批通过或拒绝代付二次确认单（POST /v1/payout/confirms/approve）。
// 安全红线：ConfirmedBy 强制由网关鉴权后的管理员登录名覆盖，禁止客户端伪造审批人绕过 allowed_approvers 白名单。
func approvePayoutConfirmHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		if ac == nil || ac.AccountID == 0 {
			errx.WriteError(w, r, errx.Unauthenticated("missing admin operator context"))
			return
		}
		var req payoutpb.ApproveConfirmReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid approve confirm body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		req.OperatorId = ac.AccountID
		req.SourceChannel = 1 // 1: 运营后台
		// 无条件覆盖 ConfirmedBy，杜绝请求体伪造审批人名绕过白名单
		req.ConfirmedBy = strings.TrimSpace(ac.LoginName)
		if req.ConfirmedBy == "" {
			req.ConfirmedBy = "admin:" + strconv.FormatUint(ac.AccountID, 10)
		}
		resp, err := svcCtx.PayoutRpc.ApproveConfirm(r.Context(), &req)
		if err != nil {
			writeTradeRPCError(w, r, "failed to approve payout confirm", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayoutPartialRefundsHandler 分页查询代付部分成功人工退回工单（GET /v1/payout/partial-refunds）。
func listPayoutPartialRefundsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayoutRpc.ListPayoutPartialRefunds(r.Context(), &payoutpb.ListPayoutPartialRefundsReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			MerchantId: uint64(parseInt64(q.Get("merchant_id"), 0)),
			OrderNo:    q.Get("order_no"),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to list payout partial refunds", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// processPayoutPartialRefundHandler 运营核实后执行代付部分成功未出款差额人工退回（POST /v1/payout/partial-refunds/process）。
func processPayoutPartialRefundHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var req payoutpb.ProcessPartialRefundReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid process partial refund body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		req.OperatorId = ac.AccountID
		resp, err := svcCtx.PayoutRpc.ProcessPartialRefund(r.Context(), &req)
		if err != nil {
			writeTradeRPCError(w, r, "failed to process payout partial refund", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayoutCreateFailsHandler 分页查询代付下单失败排查记录（GET /v1/payout/create-fails）。
func listPayoutCreateFailsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayoutRpc.ListPayoutCreateFails(r.Context(), &payoutpb.ListPayoutCreateFailsReq{
			Page:            parseInt64(q.Get("page"), 1),
			PageSize:        parseInt64(q.Get("page_size"), 20),
			MerchantId:      uint64(parseInt64(q.Get("merchant_id"), 0)),
			MerchantOrderNo: q.Get("merchant_order_no"),
			FailStage:       int32(parseInt64(q.Get("fail_stage"), 0)),
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to list payout create fails", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
