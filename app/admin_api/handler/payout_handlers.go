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
			errx.WriteError(w, r, errx.Internal("failed to get payout order", err))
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
			errx.WriteError(w, r, errx.Internal("failed to list payout order logs", err))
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
			errx.WriteError(w, r, errx.Internal("failed to sync payout order", err))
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
			errx.WriteError(w, r, errx.Internal("failed to cancel payout order", err))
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
			errx.WriteError(w, r, errx.Internal("failed to list payout confirms", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// approvePayoutConfirmHandler 运营审批通过或拒绝代付二次确认单（POST /v1/payout/confirms/approve）。
func approvePayoutConfirmHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var req payoutpb.ApproveConfirmReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid approve confirm body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		req.OperatorId = ac.AccountID
		req.SourceChannel = 1 // 1: 运营后台
		if strings.TrimSpace(req.ConfirmedBy) == "" && ac != nil && ac.AccountID > 0 {
			req.ConfirmedBy = "admin:" + strconv.FormatUint(ac.AccountID, 10)
		}
		resp, err := svcCtx.PayoutRpc.ApproveConfirm(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to approve payout confirm", err))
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
			errx.WriteError(w, r, errx.Internal("failed to list payout partial refunds", err))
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
			errx.WriteError(w, r, errx.Internal("failed to process payout partial refund", err))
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
			errx.WriteError(w, r, errx.Internal("failed to list payout create fails", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listPayoutMerchantKeysHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayoutRpc.ListPayoutMerchantKeys(r.Context(), &payoutpb.ListPayoutMerchantKeysReq{
			MerchantId: uint64(parseInt64(q.Get("merchant_id"), 0)),
			AppId:      uint64(parseInt64(q.Get("app_id"), 0)),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list payout merchant keys", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertPayoutMerchantKeyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var req payoutpb.UpsertPayoutMerchantKeyReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid payout merchant key body"))
			return
		}
		req.OperatorId = ac.AccountID
		resp, err := svcCtx.PayoutRpc.UpsertPayoutMerchantKey(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to upsert payout merchant key", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listPayoutMerchantIPsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayoutRpc.ListPayoutMerchantIPs(r.Context(), &payoutpb.ListPayoutMerchantIPsReq{
			MerchantId: uint64(parseInt64(q.Get("merchant_id"), 0)),
			AppId:      uint64(parseInt64(q.Get("app_id"), 0)),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list payout merchant ips", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertPayoutMerchantIPHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var req payoutpb.UpsertPayoutMerchantIPReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid payout merchant ip body"))
			return
		}
		req.OperatorId = ac.AccountID
		resp, err := svcCtx.PayoutRpc.UpsertPayoutMerchantIP(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to upsert payout merchant ip", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listPayoutMerchantProductsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayoutRpc.ListPayoutMerchantProducts(r.Context(), &payoutpb.ListPayoutMerchantProductsReq{
			MerchantId: uint64(parseInt64(q.Get("merchant_id"), 0)),
			AppId:      uint64(parseInt64(q.Get("app_id"), 0)),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list payout merchant products", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertPayoutMerchantProductHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req payoutpb.UpsertPayoutMerchantProductReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid payout merchant product body"))
			return
		}
		resp, err := svcCtx.PayoutRpc.UpsertPayoutMerchantProduct(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to upsert payout merchant product", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func getPayoutMerchantPolicyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayoutRpc.GetPayoutMerchantPolicy(r.Context(), &payoutpb.GetPayoutMerchantPolicyReq{
			MerchantId: uint64(parseInt64(q.Get("merchant_id"), 0)),
			AppId:      uint64(parseInt64(q.Get("app_id"), 0)),
			Currency:   q.Get("currency"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to get payout merchant policy", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertPayoutMerchantPolicyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req payoutpb.UpsertPayoutMerchantPolicyReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid payout merchant policy body"))
			return
		}
		resp, err := svcCtx.PayoutRpc.UpsertPayoutMerchantPolicy(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to upsert payout merchant policy", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func getPayoutMerchantWebhookHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayoutRpc.GetPayoutMerchantWebhook(r.Context(), &payoutpb.GetPayoutMerchantWebhookReq{
			MerchantId: uint64(parseInt64(q.Get("merchant_id"), 0)),
			AppId:      uint64(parseInt64(q.Get("app_id"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to get payout merchant webhook", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertPayoutMerchantWebhookHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var req payoutpb.UpsertPayoutMerchantWebhookReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid payout merchant webhook body"))
			return
		}
		req.OperatorId = ac.AccountID
		resp, err := svcCtx.PayoutRpc.UpsertPayoutMerchantWebhook(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to upsert payout merchant webhook", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listPayoutFeeRulesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayoutRpc.ListPayoutFeeRules(r.Context(), &payoutpb.ListPayoutFeeRulesReq{
			FeeScene:    int32(parseInt64(q.Get("fee_scene"), 0)),
			TargetType:  int32(parseInt64(q.Get("target_type"), 0)),
			TargetValue: q.Get("target_value"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list payout fee rules", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertPayoutFeeRuleHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req payoutpb.UpsertPayoutFeeRuleReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid payout fee rule body"))
			return
		}
		resp, err := svcCtx.PayoutRpc.UpsertPayoutFeeRule(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to upsert payout fee rule", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
