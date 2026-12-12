package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	notifypb "trade_go/app/notify/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
	"trade_go/pkg/trace"
)

// notifyRoutes 声明商户回调与授权模拟回调域后台路由（转发至 notify-rpc）。
func notifyRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		{Method: http.MethodGet, Path: "/v1/notify/tasks", Auth: AuthPerm, Perms: []string{perm.NotifyView}, Handler: listWebhookTasksHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/notify/logs", Auth: AuthPerm, Perms: []string{perm.NotifyView}, Handler: listWebhookLogsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/notify/resend", Auth: AuthPerm, Perms: []string{perm.NotifyResend}, Handler: resendWebhookHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/notify/mock", Auth: AuthPerm, Perms: []string{perm.NotifyMockCallback}, Handler: sendMockCallbackHandler(svcCtx)},
	}
}

// listWebhookTasksHandler 分页查询商户 Webhook 通知任务（GET /v1/notify/tasks）。
func listWebhookTasksHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.NotifyRpc.ListWebhookTasks(r.Context(), &notifypb.ListWebhookTasksReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			MerchantId: uint64(parseInt64(q.Get("merchant_id"), 0)),
			OrderNo:    q.Get("order_no"),
			NotifyNo:   q.Get("notify_no"),
			Status:     int32(parseInt64(q.Get("status"), 0)),
			BizType:    int32(parseInt64(q.Get("biz_type"), 0)),
			BizDomain:  q.Get("biz_domain"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list webhook tasks", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listWebhookLogsHandler 分页查询商户 Webhook 历次投递明细（GET /v1/notify/logs）。
func listWebhookLogsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.NotifyRpc.ListWebhookLogs(r.Context(), &notifypb.ListWebhookLogsReq{
			Page:      parseInt64(q.Get("page"), 1),
			PageSize:  parseInt64(q.Get("page_size"), 20),
			NotifyNo:  q.Get("notify_no"),
			OrderNo:   q.Get("order_no"),
			BizType:   int32(parseInt64(q.Get("biz_type"), 0)),
			BizDomain: q.Get("biz_domain"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list webhook logs", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// resendWebhookHandler 运营人工补发商户正式 Webhook 通知（POST /v1/notify/resend），支持按 notify_no 或 order_no 触发。
func resendWebhookHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			NotifyNo  string `json:"notify_no"`
			OrderNo   string `json:"order_no"`
			BizDomain string `json:"biz_domain"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid resend webhook body"))
			return
		}
		notifyNo := strings.TrimSpace(body.NotifyNo)
		orderNo := strings.TrimSpace(body.OrderNo)
		if notifyNo == "" && orderNo == "" {
			errx.WriteError(w, r, errx.BadRequest("notify_no or order_no is required"))
			return
		}
		resp, err := svcCtx.NotifyRpc.ResendWebhook(r.Context(), &notifypb.ResendWebhookReq{
			TraceId:     trace.FromContext(r.Context()),
			NotifyNo:    notifyNo,
			OrderNo:     orderNo,
			BizDomain:   strings.TrimSpace(body.BizDomain),
			OperatorId:  ac.AccountID,
			TriggerType: 3, // 3: 运营人工补发
		})
		if err != nil {
			writeTradeRPCError(w, r, "failed to resend webhook", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// sendMockCallbackHandler 发起授权测试模拟回调（POST /v1/notify/mock，与真实订单与资金隔离）。
func sendMockCallbackHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			MerchantID  uint64 `json:"merchant_id"`
			BizType     int32  `json:"biz_type"`
			MockOrderNo string `json:"mock_order_no"`
			MockStatus  string `json:"mock_status"`
			TargetURL   string `json:"target_url"`
			PayloadJSON string `json:"payload_json"`
			Reason      string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid mock callback body"))
			return
		}
		resp, err := svcCtx.NotifyRpc.SendMockCallback(r.Context(), &notifypb.SendMockCallbackReq{
			TraceId:        trace.FromContext(r.Context()),
			MerchantId:     body.MerchantID,
			BizType:        body.BizType,
			MockOrderNo:    body.MockOrderNo,
			MockStatus:     body.MockStatus,
			TargetUrl:      body.TargetURL,
			PayloadJson:    body.PayloadJSON,
			OperatorId:     ac.AccountID,
			OperatorSource: 1, // 1: 运营后台发起
			ClientIp:       ac.ClientIP,
			Reason:         body.Reason,
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to send mock callback", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
