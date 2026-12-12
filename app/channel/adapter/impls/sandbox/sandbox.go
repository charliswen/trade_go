// Package sandbox 提供面向商户联调的极简内置沙盒测试通道（sandbox）：
//   - 零配置、零魔术金额：启用即用，不需要填写任何假密钥，任意金额下单均如实返回 PENDING；
//   - 代收（Payin）：CreatePayin 返回沙盒收银台链接，由收银台页面上的【成功/失败】按钮触发标准异步回调；
//   - 代付（Payout）：CreatePayout 返回 PENDING，由管理后台或商户后台手动触发【成功/部分成功/失败】回调；
//   - 部分成功守恒：代付 PARTIAL_SUCCESS 回调严格校验 success_amount + failed_amount == amount。
package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/app/channel/adapter"
	"trade_go/pkg/httpx"
	"trade_go/pkg/payutil"
)

// AdapterCode 为内置沙盒测试通道在注册表与 t_channel.adapter_code 中的固定标识。
const AdapterCode = "sandbox"

// defaultSandboxBalance 为沙盒通道余额查询返回的固定可用测试余额。
var defaultSandboxBalance = decimal.NewFromInt(1000000)

// 编译期接口契约断言（含预授权请款/撤销扩展能力）。
var (
	_ adapter.ChannelAdapter = (*Adapter)(nil)
	_ adapter.PreauthAdapter = (*Adapter)(nil)
)

// CallbackPayload 定义沙盒收银台按钮或后台手动模拟回调提交的标准 JSON 载荷。
type CallbackPayload struct {
	BizType         adapter.BizType        `json:"biz_type"`                    // 1:代收; 2:代付; 3:退款
	OrderNo         string                 `json:"order_no"`                    // 平台订单号
	RefundNo        string                 `json:"refund_no,omitempty"`         // 平台退款单号（退款场景）
	ChannelOrderNo  string                 `json:"channel_order_no,omitempty"`  // 上游沙盒单号（留空自动补齐）
	ChannelRefundNo string                 `json:"channel_refund_no,omitempty"` // 上游沙盒退款单号（留空自动补齐）
	Status          adapter.StandardStatus `json:"status"`                      // 直接使用平台标准状态：SUCCESS / PARTIAL_SUCCESS / FINAL_FAIL / PENDING
	Currency        string                 `json:"currency"`                    // 订单币种
	Amount          string                 `json:"amount"`                      // 订单总金额（decimal 字符串）
	SuccessAmount   string                 `json:"success_amount,omitempty"`    // 实际成功金额（部分成功时必填且需满足 0 < success < amount）
	FailedAmount    string                 `json:"failed_amount,omitempty"`     // 实际失败金额（部分成功时可选，默认自动补足 amount - success）
	BankReferenceNo string                 `json:"bank_reference_no,omitempty"` // 模拟银行参考号/UTR
	RawCode         string                 `json:"raw_code,omitempty"`          // 模拟上游状态码
	RawMessage      string                 `json:"raw_message,omitempty"`       // 模拟状态/失败说明
}

// Adapter 实现面向商户 API 联调的极简无状态沙盒测试通道。
type Adapter struct{}

// New 创建沙盒测试通道实例。
func New() *Adapter { return &Adapter{} }

// Code 返回适配器固定编码 "sandbox"。
func (a *Adapter) Code() string { return AdapterCode }

// Metadata 返回沙盒通道静态元数据（零必填配置项，启用即用）。
func (a *Adapter) Metadata() adapter.ChannelMetadata {
	return adapter.ChannelMetadata{
		Code:        AdapterCode,
		Name:        "内置沙盒测试通道",
		ChannelType: adapter.ChannelTypeSandbox,
		Description: "面向商户 API 联调的内置沙盒通道（零配置、零魔术金额）：代收返回收银台链接手动模拟成功/失败，代付在后台手动模拟成功/部分成功/失败",
		Capabilities: adapter.ChannelCapabilities{
			SupportsPayin:         true,
			SupportsPayout:        true,
			SupportsPayoutCancel:  true,
			SupportsPayoutReceipt: true,
			SupportsRefund:        true,
			SupportsPreauth:       true,
			SupportsPartialPayout: true,
			SupportsBalance:       true,
		},
		SupportedMethods:    []string{"CARD", "PIX", "GCASH", "UPI", "VA", "BANK_TRANSFER", "EWALLET"},
		SupportedCurrencies: []string{"*"},
		SupportedCountries:  []string{"*"},
		TradeWays: []adapter.TradeWaySpec{
			{BizType: adapter.BizPayin, MethodCode: "CARD", Name: "Sandbox Card", DisplayName: "沙盒收银台（卡支付）", SupportedCountries: []string{"*"}, SupportedCurrencies: []string{"*"}},
			{BizType: adapter.BizPayin, MethodCode: "PIX", Name: "Sandbox PIX", DisplayName: "沙盒收银台（PIX）", SupportedCountries: []string{"*"}, SupportedCurrencies: []string{"*"}},
			{BizType: adapter.BizPayin, MethodCode: "EWALLET", Name: "Sandbox Wallet", DisplayName: "沙盒收银台（电子钱包）", SupportedCountries: []string{"*"}, SupportedCurrencies: []string{"*"}},
			{BizType: adapter.BizPayout, MethodCode: "BANK_TRANSFER", Name: "Sandbox Payout", DisplayName: "沙盒代付（后台手动回调）", SupportedCountries: []string{"*"}, SupportedCurrencies: []string{"*"}},
			{BizType: adapter.BizPayout, MethodCode: "PIX", Name: "Sandbox PIX Payout", DisplayName: "沙盒 PIX 代付（后台手动回调）", SupportedCountries: []string{"*"}, SupportedCurrencies: []string{"*"}},
		},
	}
}

// CreatePayin 发起沙盒代收下单：一律返回 PENDING 及沙盒收银台链接，由页面上的【成功/失败】按钮驱动回调。
func (a *Adapter) CreatePayin(_ context.Context, cred adapter.AccountCredentials, req adapter.PayinRequest) (*adapter.PayinResponse, error) {
	if strings.TrimSpace(req.OrderNo) == "" || !req.Amount.IsPositive() {
		return nil, fmt.Errorf("%w: order_no and positive amount are required", adapter.ErrInvalidRequest)
	}
	ccy := normalizeCurrency(req.Currency)
	if ccy == "" {
		return nil, fmt.Errorf("%w: currency is required", adapter.ErrInvalidRequest)
	}

	chOrderNo := "SBX_PI_" + req.OrderNo
	checkoutURL := joinCheckoutURL(cred.CheckoutDomain, "/sandbox/payin/"+url.PathEscape(req.OrderNo))
	exp := time.Now().UTC().Add(30 * time.Minute)
	if req.ExpireSeconds > 0 {
		exp = time.Now().UTC().Add(time.Duration(req.ExpireSeconds) * time.Second)
	}

	respStatus := adapter.StatusPending
	if req.Preauth {
		// 沙盒预授权下单默认支持通过 extra["auto_authorize"]=true 立即返回 AUTHORIZED，方便联调 Capture/Void；
		// 未指定时默认进入 PENDING，由收银台模拟按钮推进。
		if autoAuth, ok := req.Extra["auto_authorize"].(bool); ok && autoAuth {
			respStatus = adapter.StatusAuthorized
		}
	}

	var cardMeta *adapter.CardMeta
	if strings.EqualFold(strings.TrimSpace(req.MethodCode), "CARD") || req.Preauth {
		holder := "SANDBOX CARDHOLDER"
		if req.Payer != nil && strings.TrimSpace(req.Payer.FullName) != "" {
			holder = strings.TrimSpace(req.Payer.FullName)
		}
		cardMeta = &adapter.CardMeta{
			CardScheme:        "VISA",
			CardType:          "CREDIT",
			CardBin:           "411111",
			CardLast4:         "1111",
			CardFingerprint:   "sbx_fp_" + req.OrderNo,
			CardExpMonth:      "12",
			CardExpYear:       "2030",
			CardHolderName:    holder,
			IssuerCountry:     firstNonEmpty(strings.ToUpper(strings.TrimSpace(req.CountryCode)), "US"),
			BillingDescriptor: "TRADEGO*SANDBOX",
			AuthCode:          "SBXAUTH",
			ThreeDSVersion:    "2.2.0",
			ThreeDSStatus:     1,
			ECI:               "05",
		}
	}

	return &adapter.PayinResponse{
		ChannelOrderNo: chOrderNo,
		Status:         respStatus,
		Amount:         req.Amount,
		Currency:       ccy,
		CardMasked:     "411111******1111",
		CardMeta:       cardMeta,
		Checkout: &adapter.CheckoutAction{
			Type:        adapter.ActionRedirectURL,
			RedirectURL: checkoutURL,
			ExpiresAt:   &exp,
		},
		Transport: buildTransport("/sandbox/payin/create", map[string]any{
			"order_no": req.OrderNo, "currency": ccy, "amount": req.Amount.String(), "preauth": req.Preauth,
		}, map[string]any{
			"channel_order_no": chOrderNo, "status": string(respStatus), "checkout_url": checkoutURL,
		}),
	}, nil
}

// CapturePayin 对沙盒预授权订单执行全额或部分请款，返回终态 SUCCESS 与模拟清分参考号（AuthCode/ARN/RRN）。
func (a *Adapter) CapturePayin(_ context.Context, _ adapter.AccountCredentials, req adapter.CaptureRequest) (*adapter.PayinResponse, error) {
	if strings.TrimSpace(req.OrderNo) == "" && strings.TrimSpace(req.ChannelOrderNo) == "" {
		return nil, fmt.Errorf("%w: order_no or channel_order_no is required", adapter.ErrInvalidRequest)
	}
	if !req.Amount.IsPositive() {
		return nil, fmt.Errorf("%w: positive capture amount is required", adapter.ErrInvalidRequest)
	}
	chOrderNo := firstNonEmpty(req.ChannelOrderNo, "SBX_PI_"+req.OrderNo)
	ccy := normalizeCurrency(req.Currency)
	now := time.Now().UTC()
	refSuffix := strings.TrimSpace(req.CaptureNo)
	if refSuffix == "" {
		refSuffix = req.OrderNo
	}
	return &adapter.PayinResponse{
		ChannelOrderNo: chOrderNo,
		Status:         adapter.StatusSuccess,
		Amount:         req.Amount,
		ActualAmount:   req.Amount,
		Currency:       ccy,
		PaidAt:         &now,
		CardMeta: &adapter.CardMeta{
			AuthCode: "SBXCAP",
			ARN:      "ARN" + refSuffix,
			RRN:      "RRN" + refSuffix,
		},
		Transport: buildTransport("/sandbox/payin/capture", map[string]any{
			"order_no": req.OrderNo, "channel_order_no": chOrderNo, "capture_no": req.CaptureNo, "amount": req.Amount.String(), "currency": ccy,
		}, map[string]any{
			"channel_order_no": chOrderNo, "status": string(adapter.StatusSuccess), "captured_amount": req.Amount.String(),
		}),
	}, nil
}

// VoidPayin 对沙盒预授权订单执行撤销解冻，返回终态 VOIDED。
func (a *Adapter) VoidPayin(_ context.Context, _ adapter.AccountCredentials, req adapter.VoidRequest) (*adapter.PayinResponse, error) {
	if strings.TrimSpace(req.OrderNo) == "" && strings.TrimSpace(req.ChannelOrderNo) == "" {
		return nil, fmt.Errorf("%w: order_no or channel_order_no is required", adapter.ErrInvalidRequest)
	}
	chOrderNo := firstNonEmpty(req.ChannelOrderNo, "SBX_PI_"+req.OrderNo)
	return &adapter.PayinResponse{
		ChannelOrderNo: chOrderNo,
		Status:         adapter.StatusVoided,
		Transport: buildTransport("/sandbox/payin/void", map[string]any{
			"order_no": req.OrderNo, "channel_order_no": chOrderNo, "reason": req.Reason,
		}, map[string]any{
			"channel_order_no": chOrderNo, "status": string(adapter.StatusVoided),
		}),
	}, nil
}

// QueryPayin 查询沙盒代收单状态（沙盒代收终态由收银台按钮回调推进，直接查上游默认返回 PENDING）。
func (a *Adapter) QueryPayin(_ context.Context, _ adapter.AccountCredentials, req adapter.QueryPayinRequest) (*adapter.PayinResponse, error) {
	if strings.TrimSpace(req.OrderNo) == "" && strings.TrimSpace(req.ChannelOrderNo) == "" {
		return nil, fmt.Errorf("%w: order_no or channel_order_no is required", adapter.ErrInvalidRequest)
	}
	chOrderNo := firstNonEmpty(req.ChannelOrderNo, "SBX_PI_"+req.OrderNo)
	return &adapter.PayinResponse{
		ChannelOrderNo: chOrderNo,
		Status:         adapter.StatusPending,
		Currency:       normalizeCurrency(req.Currency),
		Transport:      buildTransport("/sandbox/payin/query", map[string]any{"channel_order_no": chOrderNo}, map[string]any{"status": string(adapter.StatusPending)}),
	}, nil
}

// CreateRefund 发起沙盒退款申请：返回 PENDING，等待手动模拟回调或测试推进终态。
func (a *Adapter) CreateRefund(_ context.Context, _ adapter.AccountCredentials, req adapter.RefundRequest) (*adapter.RefundResponse, error) {
	if strings.TrimSpace(req.RefundNo) == "" || !req.Amount.IsPositive() {
		return nil, fmt.Errorf("%w: refund_no and positive amount are required", adapter.ErrInvalidRequest)
	}
	chRefundNo := "SBX_RF_" + req.RefundNo
	return &adapter.RefundResponse{
		ChannelRefundNo: chRefundNo,
		Status:          adapter.StatusPending,
		RefundAmount:    req.Amount,
		Currency:        normalizeCurrency(req.Currency),
		Transport: buildTransport("/sandbox/refund/create", map[string]any{
			"refund_no": req.RefundNo, "amount": req.Amount.String(),
		}, map[string]any{"channel_refund_no": chRefundNo, "status": string(adapter.StatusPending)}),
	}, nil
}

// QueryRefund 查询沙盒退款状态。
func (a *Adapter) QueryRefund(_ context.Context, _ adapter.AccountCredentials, req adapter.QueryRefundRequest) (*adapter.RefundResponse, error) {
	if strings.TrimSpace(req.RefundNo) == "" && strings.TrimSpace(req.ChannelRefundNo) == "" {
		return nil, fmt.Errorf("%w: refund_no or channel_refund_no is required", adapter.ErrInvalidRequest)
	}
	chRefundNo := firstNonEmpty(req.ChannelRefundNo, "SBX_RF_"+req.RefundNo)
	return &adapter.RefundResponse{
		ChannelRefundNo: chRefundNo,
		Status:          adapter.StatusPending,
		Currency:        normalizeCurrency(req.Currency),
		Transport:       buildTransport("/sandbox/refund/query", map[string]any{"channel_refund_no": chRefundNo}, map[string]any{"status": string(adapter.StatusPending)}),
	}, nil
}

// CreatePayout 发起沙盒代付出款：一律返回 PENDING，待管理员后台或商户后台手动点击【成功/部分成功/失败】回调。
func (a *Adapter) CreatePayout(_ context.Context, _ adapter.AccountCredentials, req adapter.PayoutRequest) (*adapter.PayoutResponse, error) {
	if strings.TrimSpace(req.OrderNo) == "" || !req.Amount.IsPositive() {
		return nil, fmt.Errorf("%w: order_no and positive amount are required", adapter.ErrInvalidRequest)
	}
	ccy := normalizeCurrency(req.Currency)
	if ccy == "" {
		return nil, fmt.Errorf("%w: currency is required", adapter.ErrInvalidRequest)
	}
	chOrderNo := "SBX_PO_" + req.OrderNo
	return &adapter.PayoutResponse{
		ChannelOrderNo: chOrderNo,
		Status:         adapter.StatusPending,
		Amount:         req.Amount,
		Currency:       ccy,
		Cancelable:     true,
		Transport: buildTransport("/sandbox/payout/create", map[string]any{
			"order_no": req.OrderNo, "currency": ccy, "amount": req.Amount.String(),
		}, map[string]any{"channel_order_no": chOrderNo, "status": string(adapter.StatusPending)}),
	}, nil
}

// QueryPayout 查询沙盒代付单状态。
func (a *Adapter) QueryPayout(_ context.Context, _ adapter.AccountCredentials, req adapter.QueryPayoutRequest) (*adapter.PayoutResponse, error) {
	if strings.TrimSpace(req.OrderNo) == "" && strings.TrimSpace(req.ChannelOrderNo) == "" {
		return nil, fmt.Errorf("%w: order_no or channel_order_no is required", adapter.ErrInvalidRequest)
	}
	chOrderNo := firstNonEmpty(req.ChannelOrderNo, "SBX_PO_"+req.OrderNo)
	return &adapter.PayoutResponse{
		ChannelOrderNo: chOrderNo,
		Status:         adapter.StatusPending,
		Currency:       normalizeCurrency(req.Currency),
		Cancelable:     true,
		Transport:      buildTransport("/sandbox/payout/query", map[string]any{"channel_order_no": chOrderNo}, map[string]any{"status": string(adapter.StatusPending)}),
	}, nil
}

// CancelPayout 取消尚未手动回调的沙盒代付单，明确返回 Cancelled=true 与 FINAL_FAIL。
func (a *Adapter) CancelPayout(_ context.Context, _ adapter.AccountCredentials, req adapter.CancelPayoutRequest) (*adapter.CancelPayoutResponse, error) {
	if strings.TrimSpace(req.OrderNo) == "" && strings.TrimSpace(req.ChannelOrderNo) == "" {
		return nil, fmt.Errorf("%w: order_no or channel_order_no is required", adapter.ErrInvalidRequest)
	}
	chOrderNo := firstNonEmpty(req.ChannelOrderNo, "SBX_PO_"+req.OrderNo)
	return &adapter.CancelPayoutResponse{
		ChannelOrderNo: chOrderNo,
		Status:         adapter.StatusFinalFail,
		Cancelled:      true,
		Transport:      buildTransport("/sandbox/payout/cancel", map[string]any{"channel_order_no": chOrderNo, "reason": req.Reason}, map[string]any{"cancelled": true}),
	}, nil
}

// GetPayoutReceipt 返回沙盒代付测试电子回执单（支持 URL 与 STRUCTURED 结构化两种轻量形态）。
func (a *Adapter) GetPayoutReceipt(_ context.Context, cred adapter.AccountCredentials, req adapter.PayoutReceiptRequest) (*adapter.PayoutReceiptResponse, error) {
	if strings.TrimSpace(req.OrderNo) == "" && strings.TrimSpace(req.ChannelOrderNo) == "" {
		return nil, fmt.Errorf("%w: order_no or channel_order_no is required", adapter.ErrInvalidRequest)
	}
	chOrderNo := firstNonEmpty(req.ChannelOrderNo, "SBX_PO_"+req.OrderNo)
	refID := firstNonEmpty(req.OrderNo, chOrderNo)
	bankRef := "SBX_UTR_" + refID
	now := time.Now().UTC()
	exp := now.Add(24 * time.Hour)

	out := &adapter.PayoutReceiptResponse{
		ChannelOrderNo:  chOrderNo,
		BankReferenceNo: bankRef,
		IssuedAt:        &now,
		Transport:       buildTransport("/sandbox/payout/receipt", map[string]any{"channel_order_no": chOrderNo, "format": req.Format}, map[string]any{"bank_reference_no": bankRef}),
	}
	if strings.EqualFold(strings.TrimSpace(req.Format), "STRUCTURED") {
		out.ReceiptType = adapter.ReceiptTypeStructured
		out.ContentType = "application/json"
		out.StructuredData = map[string]any{
			"order_no":          req.OrderNo,
			"channel_order_no":  chOrderNo,
			"bank_reference_no": bankRef,
			"currency":          normalizeCurrency(req.Currency),
			"issued_at":         now.Format(time.RFC3339),
			"environment":       "SANDBOX",
		}
		return out, nil
	}
	out.ReceiptType = adapter.ReceiptTypeURL
	out.ContentType = "text/html"
	out.FileName = fmt.Sprintf("sandbox_receipt_%s.html", refID)
	out.ReceiptURL = joinCheckoutURL(cred.CheckoutDomain, "/sandbox/receipt/"+url.PathEscape(refID))
	out.URLExpiresAt = &exp
	return out, nil
}

// ParseCallback 解析由沙盒收银台按钮（代收成功/失败）或后台手动按钮（代付成功/部分成功/失败、退款成功/失败）发出的标准回调。
func (a *Adapter) ParseCallback(_ context.Context, cred adapter.AccountCredentials, req adapter.CallbackRequest) (*adapter.CallbackResult, error) {
	if !payutil.VerifyIPWhitelist(req.SourceIP, cred.WebhookIPWhitelist) {
		return &adapter.CallbackResult{
			VerifyStatus:     adapter.VerifyIPRejected,
			AckHTTPStatus:    http.StatusForbidden,
			AckBody:          "FORBIDDEN",
			MaskedRawPayload: httpx.MaskJSONBytes(req.RawBody),
		}, fmt.Errorf("%w: source ip %q", adapter.ErrWebhookIPDenied, req.SourceIP)
	}

	var p CallbackPayload
	if err := json.Unmarshal(req.RawBody, &p); err != nil {
		return &adapter.CallbackResult{
			VerifyStatus:     adapter.VerifySignFailed,
			AckHTTPStatus:    http.StatusBadRequest,
			AckBody:          "INVALID_PAYLOAD",
			MaskedRawPayload: httpx.MaskJSONBytes(req.RawBody),
		}, fmt.Errorf("%w: %v", adapter.ErrInvalidRequest, err)
	}

	bizType := p.BizType
	if bizType == 0 {
		bizType = req.BizType
	}
	if bizType == 0 {
		bizType = adapter.BizPayin
	}

	amount, err := parseOptDecimal(p.Amount)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid amount %q", adapter.ErrInvalidRequest, p.Amount)
	}
	successAmt, err := parseOptDecimal(p.SuccessAmount)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid success_amount %q", adapter.ErrInvalidRequest, p.SuccessAmount)
	}
	failedAmt, err := parseOptDecimal(p.FailedAmount)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid failed_amount %q", adapter.ErrInvalidRequest, p.FailedAmount)
	}

	// 沙盒本身就是平台内置通道，直接透传平台标准状态，不做异构状态码转换；非法值安全回落为 StatusUnknown
	stdStatus := adapter.StandardStatus(strings.ToUpper(strings.TrimSpace(string(p.Status))))
	switch stdStatus {
	case adapter.StatusSuccess:
		if successAmt.IsZero() && amount.IsPositive() {
			successAmt = amount
		}
		failedAmt = decimal.Zero
	case adapter.StatusFinalFail:
		successAmt = decimal.Zero
		if failedAmt.IsZero() && amount.IsPositive() {
			failedAmt = amount
		}
	case adapter.StatusPartialSuccess:
		// 代付部分成功资金守恒校验：必须满足 0 < success_amount < amount 且 success_amount + failed_amount == amount
		if bizType != adapter.BizPayout {
			return nil, fmt.Errorf("%w: PARTIAL_SUCCESS callback is only supported for payout", adapter.ErrInvalidRequest)
		}
		if !amount.IsPositive() || !successAmt.IsPositive() || !successAmt.LessThan(amount) {
			return nil, fmt.Errorf("%w: partial payout requires 0 < success_amount < amount", adapter.ErrInvalidRequest)
		}
		if failedAmt.IsZero() {
			failedAmt = amount.Sub(successAmt)
		} else if !successAmt.Add(failedAmt).Equal(amount) {
			return nil, fmt.Errorf("%w: partial payout amount conservation violated (%s + %s != %s)",
				adapter.ErrInvalidRequest, successAmt.String(), failedAmt.String(), amount.String())
		}
	case adapter.StatusPending, adapter.StatusAuthorized, adapter.StatusVoided:
	default:
		stdStatus = adapter.StatusUnknown
	}

	chOrderNo := p.ChannelOrderNo
	if chOrderNo == "" && p.OrderNo != "" {
		if bizType == adapter.BizPayout {
			chOrderNo = "SBX_PO_" + p.OrderNo
		} else {
			chOrderNo = "SBX_PI_" + p.OrderNo
		}
	}
	chRefundNo := p.ChannelRefundNo
	if chRefundNo == "" && p.RefundNo != "" {
		chRefundNo = "SBX_RF_" + p.RefundNo
	}

	now := time.Now().UTC()
	var paidAt *time.Time
	if stdStatus == adapter.StatusSuccess || stdStatus == adapter.StatusPartialSuccess {
		paidAt = &now
	}

	return &adapter.CallbackResult{
		VerifyStatus:     adapter.VerifyPassed,
		BizType:          bizType,
		OrderNo:          strings.TrimSpace(p.OrderNo),
		RefundNo:         strings.TrimSpace(p.RefundNo),
		ChannelOrderNo:   chOrderNo,
		ChannelRefundNo:  chRefundNo,
		Status:           stdStatus,
		Amount:           amount,
		ActualAmount:     successAmt,
		SuccessAmount:    successAmt,
		FailedAmount:     failedAmt,
		Currency:         normalizeCurrency(p.Currency),
		BankReferenceNo:  strings.TrimSpace(p.BankReferenceNo),
		PaidAt:           paidAt,
		AckHTTPStatus:    http.StatusOK,
		AckBody:          "SUCCESS",
		AckContentType:   "text/plain; charset=utf-8",
		RawCode:          firstNonEmpty(p.RawCode, string(stdStatus)),
		RawMessage:       strings.TrimSpace(p.RawMessage),
		MaskedRawPayload: httpx.MaskJSONBytes(req.RawBody),
	}, nil
}

// QueryBalance 返回沙盒固定测试余额，便于后台渠道余额页面联调展示。
func (a *Adapter) QueryBalance(_ context.Context, _ adapter.AccountCredentials, req adapter.BalanceRequest) (*adapter.BalanceResponse, error) {
	ccy := normalizeCurrency(req.Currency)
	if ccy == "" {
		ccy = "USD"
	}
	now := time.Now().UTC()
	return &adapter.BalanceResponse{
		Currency:  ccy,
		Total:     defaultSandboxBalance,
		Available: defaultSandboxBalance,
		Frozen:    decimal.Zero,
		Unsettled: decimal.Zero,
		UpdatedAt: &now,
		Transport: buildTransport("/sandbox/balance/query", map[string]any{"currency": ccy}, map[string]any{"available": defaultSandboxBalance.String()}),
	}, nil
}

// joinCheckoutURL 按「通道/全局兜底收银台域名 + 相对路径」拼接地址；若两者均未配置，则直接返回相对路径。
func joinCheckoutURL(domain, path string) string {
	base := strings.TrimRight(strings.TrimSpace(domain), "/")
	if base == "" {
		return path
	}
	return base + path
}

func normalizeCurrency(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func parseOptDecimal(raw string) (decimal.Decimal, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return decimal.Zero, nil
	}
	return decimal.NewFromString(s)
}

func buildTransport(endpoint string, reqBody, respBody map[string]any) adapter.TransportMeta {
	reqBytes, _ := json.Marshal(reqBody)
	respBytes, _ := json.Marshal(respBody)
	return adapter.TransportMeta{
		Endpoint:       endpoint,
		HTTPStatus:     http.StatusOK,
		UpstreamMs:     1,
		MaskedRequest:  string(reqBytes),
		MaskedResponse: string(respBytes),
	}
}
