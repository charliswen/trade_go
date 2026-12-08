package handler

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strings"
	"time"

	"trade_go/app/admin_api/svc"
	chpb "trade_go/app/channel/rpc/pb"
	mchpb "trade_go/app/merchant/rpc/pb"
	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
	"trade_go/pkg/trace"
)

// GenTestOrderNo 生成带固定测试前缀的唯一测试单号。
func GenTestOrderNo(prefix string) string {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	seq := int64(0)
	if err == nil {
		seq = n.Int64()
	}
	return fmt.Sprintf("%s_%d_%04d", prefix, time.Now().UnixMilli(), seq)
}

// clientIPFromRequest 优先提取管理员来源 IP，缺失时回退请求对端地址。
func clientIPFromRequest(r *http.Request) string {
	ac, _ := adminauth.FromContext(r.Context())
	if ip := strings.TrimSpace(operatorClientIP(ac)); ip != "" {
		return ip
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if first, _, ok := strings.Cut(xff, ","); ok {
			xff = first
		}
		if trimmed := strings.TrimSpace(xff); trimmed != "" {
			return trimmed
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	if strings.TrimSpace(r.RemoteAddr) != "" {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return "127.0.0.1"
}

// fetchLatestChannelTradeLog 尽力查询最近一条匹配的通道报文日志用于前端联调排查，失败时静默返回 nil。
func fetchLatestChannelTradeLog(ctx context.Context, svcCtx *svc.ServiceContext, bizType int32, orderNo string, channelLogID uint64) *chpb.ChannelTradeLogInfo {
	if svcCtx == nil || svcCtx.ChannelRpc == nil || strings.TrimSpace(orderNo) == "" {
		return nil
	}
	resp, err := svcCtx.ChannelRpc.ListChannelTradeLogs(ctx, &chpb.ListChannelTradeLogsReq{
		BizType:  bizType,
		OrderNo:  orderNo,
		Page:     1,
		PageSize: 5,
	})
	if err != nil || resp == nil || len(resp.Items) == 0 {
		return nil
	}
	if channelLogID > 0 {
		for _, item := range resp.Items {
			if item.Id == channelLogID {
				return item
			}
		}
	}
	return resp.Items[0]
}

// lookupChannelAdapterCode 尽力反查指定通道编码绑定的适配器编码（如 sandbox / payplus）。
func lookupChannelAdapterCode(ctx context.Context, svcCtx *svc.ServiceContext, channelCode string) string {
	target := strings.TrimSpace(channelCode)
	if svcCtx == nil || svcCtx.ChannelRpc == nil || target == "" {
		return ""
	}
	resp, err := svcCtx.ChannelRpc.ListChannels(ctx, &chpb.ListChannelsReq{
		Keyword:  target,
		Page:     1,
		PageSize: 100,
	})
	if err != nil || resp == nil {
		return ""
	}
	for _, ch := range resp.Items {
		if strings.EqualFold(ch.ChannelCode, target) {
			return strings.TrimSpace(ch.AdapterCode)
		}
	}
	return ""
}

// testChannelPayinHandler 通道直连代收拨测（POST /v1/channels/test/payin）：不落业务订单，直调 channel_rpc 验通。
func testChannelPayinHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		ChannelCode string `json:"channel_code"`
		AccountCode string `json:"account_code"`
		MethodCode  string `json:"method_code"`
		CountryCode string `json:"country_code"`
		Currency    string `json:"currency"`
		Amount      string `json:"amount"`
		OrderNo     string `json:"order_no"`
		ReturnURL   string `json:"return_url"`
		NotifyURL   string `json:"notify_url"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var body reqBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		if strings.TrimSpace(body.ChannelCode) == "" && strings.TrimSpace(body.AccountCode) == "" {
			errx.WriteError(w, r, errx.BadRequest("channel_code or account_code is required"))
			return
		}
		if strings.TrimSpace(body.MethodCode) == "" || strings.TrimSpace(body.Currency) == "" || strings.TrimSpace(body.Amount) == "" {
			errx.WriteError(w, r, errx.BadRequest("method_code, currency and amount are required"))
			return
		}
		orderNo := strings.TrimSpace(body.OrderNo)
		if orderNo == "" {
			orderNo = GenTestOrderNo("TEST_PI")
		}
		resp, err := svcCtx.ChannelRpc.CreatePayin(r.Context(), &chpb.CreatePayinReq{
			TraceId:     trace.FromContext(r.Context()),
			OrderNo:     orderNo,
			MerchantId:  0,
			ChannelCode: strings.TrimSpace(body.ChannelCode),
			AccountCode: strings.TrimSpace(body.AccountCode),
			MethodCode:  strings.ToUpper(strings.TrimSpace(body.MethodCode)),
			CountryCode: strings.ToUpper(strings.TrimSpace(body.CountryCode)),
			Currency:    strings.ToUpper(strings.TrimSpace(body.Currency)),
			MinorUnit:   2,
			Amount:      strings.TrimSpace(body.Amount),
			ClientIp:    clientIPFromRequest(r),
			ReturnUrl:   strings.TrimSpace(body.ReturnURL),
			NotifyUrl:   strings.TrimSpace(body.NotifyURL),
			T1UnixMs:    time.Now().UnixMilli(),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to test channel payin", err)
			return
		}
		tradeLog := fetchLatestChannelTradeLog(r.Context(), svcCtx, 1, orderNo, resp.ChannelLogId)
		writeJSON(w, http.StatusOK, map[string]any{
			"order_no":  orderNo,
			"result":    resp,
			"trade_log": tradeLog,
		})
	}
}

// testChannelPayoutHandler 通道直连代付拨测（POST /v1/channels/test/payout）：不冻结商户资金，直调 channel_rpc 验通。
func testChannelPayoutHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		ChannelCode string `json:"channel_code"`
		AccountCode string `json:"account_code"`
		MethodCode  string `json:"method_code"`
		CountryCode string `json:"country_code"`
		Currency    string `json:"currency"`
		Amount      string `json:"amount"`
		OrderNo     string `json:"order_no"`
		BankCode    string `json:"bank_code"`
		AccountNo   string `json:"account_no"`
		AccountName string `json:"account_name"`
		NotifyURL   string `json:"notify_url"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var body reqBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		if strings.TrimSpace(body.ChannelCode) == "" && strings.TrimSpace(body.AccountCode) == "" {
			errx.WriteError(w, r, errx.BadRequest("channel_code or account_code is required"))
			return
		}
		if strings.TrimSpace(body.MethodCode) == "" || strings.TrimSpace(body.Currency) == "" || strings.TrimSpace(body.Amount) == "" {
			errx.WriteError(w, r, errx.BadRequest("method_code, currency and amount are required"))
			return
		}
		orderNo := strings.TrimSpace(body.OrderNo)
		if orderNo == "" {
			orderNo = GenTestOrderNo("TEST_PO")
		}
		resp, err := svcCtx.ChannelRpc.CreatePayout(r.Context(), &chpb.CreatePayoutReq{
			TraceId:     trace.FromContext(r.Context()),
			OrderNo:     orderNo,
			MerchantId:  0,
			ChannelCode: strings.TrimSpace(body.ChannelCode),
			AccountCode: strings.TrimSpace(body.AccountCode),
			MethodCode:  strings.ToUpper(strings.TrimSpace(body.MethodCode)),
			CountryCode: strings.ToUpper(strings.TrimSpace(body.CountryCode)),
			Currency:    strings.ToUpper(strings.TrimSpace(body.Currency)),
			MinorUnit:   2,
			Amount:      strings.TrimSpace(body.Amount),
			BankCode:    strings.TrimSpace(body.BankCode),
			AccountNo:   strings.TrimSpace(body.AccountNo),
			AccountName: strings.TrimSpace(body.AccountName),
			NotifyUrl:   strings.TrimSpace(body.NotifyURL),
			T1UnixMs:    time.Now().UnixMilli(),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to test channel payout", err)
			return
		}
		tradeLog := fetchLatestChannelTradeLog(r.Context(), svcCtx, 2, orderNo, resp.ChannelLogId)
		writeJSON(w, http.StatusOK, map[string]any{
			"order_no":  orderNo,
			"result":    resp,
			"trade_log": tradeLog,
		})
	}
}

// testChannelQueryHandler 通道直连查单拨测（POST /v1/channels/test/query）：直调上游代收或代付查单接口。
func testChannelQueryHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		BizType        int32  `json:"biz_type"`
		ChannelCode    string `json:"channel_code"`
		AccountCode    string `json:"account_code"`
		OrderNo        string `json:"order_no"`
		ChannelOrderNo string `json:"channel_order_no"`
		Currency       string `json:"currency"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var body reqBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		if body.BizType != 1 && body.BizType != 2 {
			errx.WriteError(w, r, errx.BadRequest("biz_type must be 1 (payin) or 2 (payout)"))
			return
		}
		if strings.TrimSpace(body.OrderNo) == "" && strings.TrimSpace(body.ChannelOrderNo) == "" {
			errx.WriteError(w, r, errx.BadRequest("order_no or channel_order_no is required"))
			return
		}
		if strings.TrimSpace(body.ChannelCode) == "" && strings.TrimSpace(body.AccountCode) == "" {
			errx.WriteError(w, r, errx.BadRequest("channel_code or account_code is required"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		if body.BizType == 1 {
			resp, err := svcCtx.ChannelRpc.QueryPayin(r.Context(), &chpb.QueryPayinReq{
				TraceId:        trace.FromContext(r.Context()),
				OrderNo:        strings.TrimSpace(body.OrderNo),
				ChannelOrderNo: strings.TrimSpace(body.ChannelOrderNo),
				ChannelCode:    strings.TrimSpace(body.ChannelCode),
				AccountCode:    strings.TrimSpace(body.AccountCode),
				TriggerType:    3,
				OperatorId:     operatorAccountID(ac),
				Currency:       strings.ToUpper(strings.TrimSpace(body.Currency)),
			})
			if err != nil {
				writeChannelRPCError(w, r, "failed to query channel payin", err)
				return
			}
			tradeLog := fetchLatestChannelTradeLog(r.Context(), svcCtx, 1, body.OrderNo, resp.ChannelLogId)
			writeJSON(w, http.StatusOK, map[string]any{
				"biz_type":  1,
				"result":    resp,
				"trade_log": tradeLog,
			})
			return
		}

		resp, err := svcCtx.ChannelRpc.QueryPayout(r.Context(), &chpb.QueryPayoutReq{
			TraceId:        trace.FromContext(r.Context()),
			OrderNo:        strings.TrimSpace(body.OrderNo),
			ChannelOrderNo: strings.TrimSpace(body.ChannelOrderNo),
			ChannelCode:    strings.TrimSpace(body.ChannelCode),
			AccountCode:    strings.TrimSpace(body.AccountCode),
			TriggerType:    3,
			OperatorId:     operatorAccountID(ac),
			Currency:       strings.ToUpper(strings.TrimSpace(body.Currency)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to query channel payout", err)
			return
		}
		tradeLog := fetchLatestChannelTradeLog(r.Context(), svcCtx, 2, body.OrderNo, resp.ChannelLogId)
		writeJSON(w, http.StatusOK, map[string]any{
			"biz_type":  2,
			"result":    resp,
			"trade_log": tradeLog,
		})
	}
}

// testMerchantPayinHandler 商户全链路代收测试下单（POST /v1/channels/test/merchant-payin）。
func testMerchantPayinHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		MerchantID      uint64 `json:"merchant_id"`
		AppID           uint64 `json:"app_id"`
		MethodCode      string `json:"method_code"`
		CountryCode     string `json:"country_code"`
		Currency        string `json:"currency"`
		Amount          string `json:"amount"`
		MerchantOrderNo string `json:"merchant_order_no"`
		Subject         string `json:"subject"`
		PayerName       string `json:"payer_name"`
		PayerEmail      string `json:"payer_email"`
		PayerPhone      string `json:"payer_phone"`
		ReturnURL       string `json:"return_url"`
		NotifyURL       string `json:"notify_url"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var body reqBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		if body.MerchantID == 0 || strings.TrimSpace(body.MethodCode) == "" || strings.TrimSpace(body.Currency) == "" || strings.TrimSpace(body.Amount) == "" {
			errx.WriteError(w, r, errx.BadRequest("merchant_id, method_code, currency and amount are required"))
			return
		}
		mResp, err := svcCtx.MerchantRpc.GetMerchant(r.Context(), &mchpb.GetMerchantReq{Id: body.MerchantID})
		if err != nil || mResp == nil || mResp.Merchant == nil {
			writeMerchantRPCError(w, r, "failed to load merchant", err)
			return
		}
		merchantOrderNo := strings.TrimSpace(body.MerchantOrderNo)
		if merchantOrderNo == "" {
			merchantOrderNo = GenTestOrderNo("TEST_MCH_PI")
		}
		resp, err := svcCtx.PayinRpc.CreatePayinOrder(r.Context(), &payinpb.CreatePayinOrderReq{
			TraceId:         trace.FromContext(r.Context()),
			MerchantId:      body.MerchantID,
			AppId:           body.AppID,
			MerchantOrderNo: merchantOrderNo,
			MethodCode:      strings.ToUpper(strings.TrimSpace(body.MethodCode)),
			CountryCode:     strings.ToUpper(strings.TrimSpace(body.CountryCode)),
			Currency:        strings.ToUpper(strings.TrimSpace(body.Currency)),
			Amount:          strings.TrimSpace(body.Amount),
			ClientIp:        clientIPFromRequest(r),
			ReturnUrl:       strings.TrimSpace(body.ReturnURL),
			NotifyUrl:       strings.TrimSpace(body.NotifyURL),
			MerchantNo:      mResp.Merchant.MerchantNo,
			Subject:         strings.TrimSpace(body.Subject),
			PayerName:       strings.TrimSpace(body.PayerName),
			PayerEmail:      strings.TrimSpace(body.PayerEmail),
			PayerPhone:      strings.TrimSpace(body.PayerPhone),
			OrderFrom:       4, // 4: 测试网关
			T1UnixMs:        time.Now().UnixMilli(),
			GroupIds:        mResp.GroupIds,
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to create merchant test payin order", err)
			return
		}
		adapterCode := ""
		var tradeLog *chpb.ChannelTradeLogInfo
		if resp.Order != nil {
			adapterCode = lookupChannelAdapterCode(r.Context(), svcCtx, resp.Order.ChannelCode)
			tradeLog = fetchLatestChannelTradeLog(r.Context(), svcCtx, 1, resp.Order.OrderNo, 0)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"order":        resp.Order,
			"adapter_code": adapterCode,
			"trade_log":    tradeLog,
		})
	}
}

// testMerchantPayoutHandler 商户全链路代付测试下单（POST /v1/channels/test/merchant-payout）。
func testMerchantPayoutHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		MerchantID      uint64 `json:"merchant_id"`
		AppID           uint64 `json:"app_id"`
		MethodCode      string `json:"method_code"`
		CountryCode     string `json:"country_code"`
		Currency        string `json:"currency"`
		Amount          string `json:"amount"`
		MerchantOrderNo string `json:"merchant_order_no"`
		BankCode        string `json:"bank_code"`
		BankName        string `json:"bank_name"`
		BankBranch      string `json:"bank_branch"`
		AccountNo       string `json:"account_no"`
		AccountName     string `json:"account_name"`
		PayeeType       string `json:"payee_type"`
		PayeeEmail      string `json:"payee_email"`
		PayeePhone      string `json:"payee_phone"`
		SwiftBic        string `json:"swift_bic"`
		RoutingNo       string `json:"routing_no"`
		NotifyURL       string `json:"notify_url"`
		Remark          string `json:"remark"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var body reqBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		if body.MerchantID == 0 || strings.TrimSpace(body.MethodCode) == "" || strings.TrimSpace(body.Currency) == "" || strings.TrimSpace(body.Amount) == "" || strings.TrimSpace(body.AccountNo) == "" {
			errx.WriteError(w, r, errx.BadRequest("merchant_id, method_code, currency, amount and account_no are required"))
			return
		}
		mResp, err := svcCtx.MerchantRpc.GetMerchant(r.Context(), &mchpb.GetMerchantReq{Id: body.MerchantID})
		if err != nil || mResp == nil || mResp.Merchant == nil {
			writeMerchantRPCError(w, r, "failed to load merchant", err)
			return
		}
		merchantOrderNo := strings.TrimSpace(body.MerchantOrderNo)
		if merchantOrderNo == "" {
			merchantOrderNo = GenTestOrderNo("TEST_MCH_PO")
		}
		resp, err := svcCtx.PayoutRpc.CreatePayoutOrder(r.Context(), &payoutpb.CreatePayoutOrderReq{
			TraceId:         trace.FromContext(r.Context()),
			MerchantId:      body.MerchantID,
			AppId:           body.AppID,
			MerchantOrderNo: merchantOrderNo,
			MethodCode:      strings.ToUpper(strings.TrimSpace(body.MethodCode)),
			CountryCode:     strings.ToUpper(strings.TrimSpace(body.CountryCode)),
			Currency:        strings.ToUpper(strings.TrimSpace(body.Currency)),
			ApplyAmount:     strings.TrimSpace(body.Amount),
			BankCode:        strings.TrimSpace(body.BankCode),
			AccountNo:       strings.TrimSpace(body.AccountNo),
			AccountName:     strings.TrimSpace(body.AccountName),
			NotifyUrl:       strings.TrimSpace(body.NotifyURL),
			MerchantNo:      mResp.Merchant.MerchantNo,
			PayeeType:       strings.TrimSpace(body.PayeeType),
			BankName:        strings.TrimSpace(body.BankName),
			BankBranch:      strings.TrimSpace(body.BankBranch),
			SwiftBic:        strings.TrimSpace(body.SwiftBic),
			RoutingNo:       strings.TrimSpace(body.RoutingNo),
			PayeePhone:      strings.TrimSpace(body.PayeePhone),
			PayeeEmail:      strings.TrimSpace(body.PayeeEmail),
			ClientIp:        clientIPFromRequest(r),
			Remark:          strings.TrimSpace(body.Remark),
			OrderFrom:       4, // 4: 测试网关
			T1UnixMs:        time.Now().UnixMilli(),
			GroupIds:        mResp.GroupIds,
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to create merchant test payout order", err)
			return
		}
		adapterCode := ""
		var tradeLog *chpb.ChannelTradeLogInfo
		if resp.Order != nil {
			adapterCode = lookupChannelAdapterCode(r.Context(), svcCtx, resp.Order.ChannelCode)
			tradeLog = fetchLatestChannelTradeLog(r.Context(), svcCtx, 2, resp.Order.OrderNo, 0)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"order":           resp.Order,
			"require_confirm": resp.RequireConfirm,
			"confirm_no":      resp.ConfirmNo,
			"adapter_code":    adapterCode,
			"trade_log":       tradeLog,
		})
	}
}

// sandboxCallbackTestHandler 沙盒订单一键模拟上游回调（POST /v1/channels/test/sandbox-callback）：
// 仅允许对 adapter_code == "sandbox" 的订单触发模拟回调，严禁作用于真实上游通道订单。
func sandboxCallbackTestHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		BizType        int32  `json:"biz_type"`
		OrderNo        string `json:"order_no"`
		StandardStatus string `json:"standard_status"`
		SuccessAmount  string `json:"success_amount"`
		FailReason     string `json:"fail_reason"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var body reqBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		orderNo := strings.TrimSpace(body.OrderNo)
		stdStatus := strings.ToUpper(strings.TrimSpace(body.StandardStatus))
		if (body.BizType != 1 && body.BizType != 2) || orderNo == "" || stdStatus == "" {
			errx.WriteError(w, r, errx.BadRequest("biz_type (1/2), order_no and standard_status are required"))
			return
		}

		if body.BizType == 1 {
			if stdStatus != "SUCCESS" && stdStatus != "FINAL_FAIL" {
				errx.WriteError(w, r, errx.BadRequest("payin sandbox callback status must be SUCCESS or FINAL_FAIL"))
				return
			}
			ordResp, err := svcCtx.PayinRpc.GetPayinOrder(r.Context(), &payinpb.GetPayinOrderReq{OrderNo: orderNo})
			if err != nil || ordResp == nil || ordResp.Order == nil {
				writeChannelRPCError(w, r, "failed to load payin order", err)
				return
			}
			adapterCode := lookupChannelAdapterCode(r.Context(), svcCtx, ordResp.Order.ChannelCode)
			if adapterCode != "sandbox" {
				errx.WriteError(w, r, errx.BadRequest(fmt.Sprintf("sandbox callback only allowed for sandbox adapter (got %q)", adapterCode)))
				return
			}
			paidAmount := ""
			failReason := ""
			stdErr := ""
			if stdStatus == "SUCCESS" {
				paidAmount = ordResp.Order.Amount
			} else {
				stdErr = "SANDBOX_MOCK_FAIL"
				failReason = strings.TrimSpace(body.FailReason)
				if failReason == "" {
					failReason = "sandbox test simulated failure"
				}
			}
			cbResp, err := svcCtx.PayinRpc.HandleChannelCallback(r.Context(), &payinpb.HandleChannelCallbackReq{
				TraceId:        trace.FromContext(r.Context()),
				OrderNo:        orderNo,
				ChannelOrderNo: ordResp.Order.ChannelOrderNo,
				StandardStatus: stdStatus,
				PaidAmount:     paidAmount,
				StdErrorCode:   stdErr,
				RawErrorCode:   stdErr,
				FailReason:     failReason,
			})
			if err != nil {
				writeChannelRPCError(w, r, "failed to simulate payin sandbox callback", err)
				return
			}
			latest, _ := svcCtx.PayinRpc.GetPayinOrder(r.Context(), &payinpb.GetPayinOrderReq{OrderNo: orderNo})
			var latestOrder any
			if latest != nil {
				latestOrder = latest.Order
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"transitioned":   cbResp.Transitioned,
				"current_status": cbResp.CurrentStatus,
				"order":          latestOrder,
			})
			return
		}

		if stdStatus != "SUCCESS" && stdStatus != "PARTIAL_SUCCESS" && stdStatus != "FINAL_FAIL" {
			errx.WriteError(w, r, errx.BadRequest("payout sandbox callback status must be SUCCESS, PARTIAL_SUCCESS or FINAL_FAIL"))
			return
		}
		ordResp, err := svcCtx.PayoutRpc.GetPayoutOrder(r.Context(), &payoutpb.GetPayoutOrderReq{OrderNo: orderNo})
		if err != nil || ordResp == nil || ordResp.Order == nil {
			writeChannelRPCError(w, r, "failed to load payout order", err)
			return
		}
		adapterCode := lookupChannelAdapterCode(r.Context(), svcCtx, ordResp.Order.ChannelCode)
		if adapterCode != "sandbox" {
			errx.WriteError(w, r, errx.BadRequest(fmt.Sprintf("sandbox callback only allowed for sandbox adapter (got %q)", adapterCode)))
			return
		}
		successAmt := ""
		failReason := ""
		stdErr := ""
		switch stdStatus {
		case "SUCCESS":
			successAmt = ordResp.Order.ApplyAmount
		case "PARTIAL_SUCCESS":
			successAmt = strings.TrimSpace(body.SuccessAmount)
			if successAmt == "" {
				errx.WriteError(w, r, errx.BadRequest("success_amount is required for PARTIAL_SUCCESS"))
				return
			}
		case "FINAL_FAIL":
			stdErr = "SANDBOX_MOCK_FAIL"
			failReason = strings.TrimSpace(body.FailReason)
			if failReason == "" {
				failReason = "sandbox test simulated payout failure"
			}
		}
		cbResp, err := svcCtx.PayoutRpc.HandleChannelCallback(r.Context(), &payoutpb.HandleChannelCallbackReq{
			TraceId:        trace.FromContext(r.Context()),
			OrderNo:        orderNo,
			ChannelOrderNo: ordResp.Order.ChannelOrderNo,
			StandardStatus: stdStatus,
			SuccessAmount:  successAmt,
			StdErrorCode:   stdErr,
			RawErrorCode:   stdErr,
			FailReason:     failReason,
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to simulate payout sandbox callback", err)
			return
		}
		latest, _ := svcCtx.PayoutRpc.GetPayoutOrder(r.Context(), &payoutpb.GetPayoutOrderReq{OrderNo: orderNo})
		var latestOrder any
		if latest != nil {
			latestOrder = latest.Order
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"transitioned":   cbResp.Transitioned,
			"current_status": cbResp.CurrentStatus,
			"order":          latestOrder,
		})
	}
}
