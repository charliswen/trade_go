package payplus

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/app/channel/adapter"
	"trade_go/pkg/mask"
)

// 编译期接口契约断言。
var _ adapter.ChannelAdapter = (*Adapter)(nil)

var cashAppTagRegex = regexp.MustCompile(`^[a-zA-Z0-9]*[a-zA-Z]+[a-zA-Z0-9]+$`)

// Adapter 实现 PayPlus 上游通道的标准 ChannelAdapter 契约（覆盖代收、代付、查单、回调与四维余额查询）。
type Adapter struct {
	httpClient *http.Client // 可选注入（单元测试使用自定义 RoundTripper，生产留空走 pkg/httpx）
	nowFunc    func() time.Time
}

// New 创建生产可用的 PayPlus 适配器实例。
func New() *Adapter {
	return &Adapter{
		nowFunc: func() time.Time { return time.Now().UTC() },
	}
}

// NewWithHTTPClient 创建注入自定义 HTTP 客户端与时钟的 PayPlus 适配器实例（专供确定性离线测试使用）。
func NewWithHTTPClient(client *http.Client, nowFn func() time.Time) *Adapter {
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &Adapter{
		httpClient: client,
		nowFunc:    nowFn,
	}
}

// Code 返回适配器唯一标识 "payplus"。
func (a *Adapter) Code() string { return AdapterCode }

// Metadata 返回 PayPlus 通道的静态能力声明、支持国家/币种、交易方式与动态表单 Schema。
func (a *Adapter) Metadata() adapter.ChannelMetadata {
	return adapter.ChannelMetadata{
		Code:        AdapterCode,
		Name:        "PayPlus 跨境通道",
		ChannelType: adapter.ChannelTypeComposite,
		Description: "PayPlus 美/英/欧/加/澳代收与代付综合通道（代收支持混合加密下单、查单与全额退款；代付支持 PayPal/USD ACH/GBP FasterPayments/EUR SEPA IBAN/Debit Card/CashApp 及 H5 领取链接、PayPal 订单取消与卡有效性预校验）",
		Capabilities: adapter.ChannelCapabilities{
			SupportsPayin:         true,
			SupportsPayout:        true,
			SupportsPayoutCancel:  true,
			SupportsPayoutReceipt: false,
			SupportsRefund:        true,
			SupportsBalance:       true,
		},
		SupportedMethods:    []string{"APPLE_PAY", "PAYPAL", "CREDIT_CARD", "GOOGLE_PAY", "CASH_APP", "ACH", "BANK_TRANSFER", "BANK_CARD", "H5_CLAIM"},
		SupportedCurrencies: []string{"USD", "GBP", "EUR", "CAD", "AUD"},
		SupportedCountries:  []string{"US", "GB", "DE", "FR", "CA", "IT", "EU", "AU"},
		ConfigSchema:        configSchema(),
		TradeWays: []adapter.TradeWaySpec{
			{BizType: adapter.BizPayin, MethodCode: "APPLE_PAY", Name: "Apple Pay", DisplayName: "PayPlus Apple Pay 代收", SupportedCountries: []string{"US", "GB", "EU", "AU"}, SupportedCurrencies: []string{"USD", "GBP", "EUR", "AUD"}},
			{BizType: adapter.BizPayin, MethodCode: "PAYPAL", Name: "PayPal", DisplayName: "PayPlus PayPal 代收", SupportedCountries: []string{"US", "GB", "EU", "AU"}, SupportedCurrencies: []string{"USD", "GBP", "EUR", "AUD"}},
			{BizType: adapter.BizPayin, MethodCode: "CREDIT_CARD", Name: "Credit Card", DisplayName: "PayPlus 信用卡代收", SupportedCountries: []string{"US", "GB", "EU", "AU"}, SupportedCurrencies: []string{"USD", "GBP", "EUR", "AUD"}},
			{BizType: adapter.BizPayin, MethodCode: "GOOGLE_PAY", Name: "Google Pay", DisplayName: "PayPlus Google Pay 代收", SupportedCountries: []string{"US", "GB", "EU", "AU"}, SupportedCurrencies: []string{"USD", "GBP", "EUR", "AUD"}},
			{BizType: adapter.BizPayin, MethodCode: "CASH_APP", Name: "Cash App", DisplayName: "PayPlus Cash App 代收", SupportedCountries: []string{"US"}, SupportedCurrencies: []string{"USD"}},
			{BizType: adapter.BizPayout, MethodCode: "PAYPAL", Name: "PayPal Payout", DisplayName: "PayPlus PayPal 代付", SupportedCountries: []string{"US", "GB", "DE", "FR", "CA", "IT"}, SupportedCurrencies: []string{"USD", "EUR", "GBP", "CAD"}},
			{BizType: adapter.BizPayout, MethodCode: "ACH", Name: "US ACH Bank Transfer", DisplayName: "PayPlus 美国 ACH 银行转账代付", SupportedCountries: []string{"US"}, SupportedCurrencies: []string{"USD"}},
			{BizType: adapter.BizPayout, MethodCode: "BANK_TRANSFER", Name: "Bank Transfer Payout", DisplayName: "PayPlus 多币种银行账户代付（USD/GBP/EUR）", SupportedCountries: []string{"US", "GB", "DE", "FR"}, SupportedCurrencies: []string{"USD", "GBP", "EUR"}},
			{BizType: adapter.BizPayout, MethodCode: "BANK_CARD", Name: "Debit Card Payout", DisplayName: "PayPlus 借记卡代付", SupportedCountries: []string{"US"}, SupportedCurrencies: []string{"USD"}},
			{BizType: adapter.BizPayout, MethodCode: "CASH_APP", Name: "Cash App Payout", DisplayName: "PayPlus Cash App 代付", SupportedCountries: []string{"US"}, SupportedCurrencies: []string{"USD"}},
			{BizType: adapter.BizPayout, MethodCode: "APPLE_PAY", Name: "Apple Pay H5 Claim", DisplayName: "PayPlus Apple Pay H5 领取链接代付", RequiresClaimLink: true, SupportedCountries: []string{"US"}, SupportedCurrencies: []string{"USD"}},
			{BizType: adapter.BizPayout, MethodCode: "H5_CLAIM", Name: "Multi-Method H5 Claim", DisplayName: "PayPlus 综合 H5 领取链接代付（Card/PayPal/ApplePay）", RequiresClaimLink: true, SupportedCountries: []string{"US"}, SupportedCurrencies: []string{"USD"}},
		},
	}
}

// CreatePayin 发起 PayPlus 代收下单（POST /up-apis/merchant/payment），返回上游单号与收银台跳转链接。
func (a *Adapter) CreatePayin(ctx context.Context, cred adapter.AccountCredentials, req adapter.PayinRequest) (*adapter.PayinResponse, error) {
	if strings.TrimSpace(req.OrderNo) == "" || !req.Amount.IsPositive() {
		return nil, fmt.Errorf("%w: order_no and positive amount are required", adapter.ErrInvalidRequest)
	}
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	pmCode, err := payinMethodCode(req.MethodCode)
	if err != nil {
		return nil, err
	}

	country := strings.ToUpper(strings.TrimSpace(req.CountryCode))
	if country == "" {
		country = "US"
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "USD"
	}
	returnURL := strings.TrimSpace(req.ReturnURL)
	if returnURL == "" {
		returnURL = cred.ReturnURL
	}
	cancelURL := strings.TrimSpace(req.CancelReturnURL)
	if cancelURL == "" {
		cancelURL = returnURL
	}

	var (
		payerFull, payerFirst, payerLast     string
		payerEmail, payerPhone, userID       string
		payerBirthday, cachedUpstreamUserID  string
		stateCode, zipCode                   string
	)
	if req.Payer != nil {
		payerFull = req.Payer.FullName
		payerFirst = req.Payer.FirstName
		payerLast = req.Payer.LastName
		payerEmail = req.Payer.Email
		payerPhone = req.Payer.Phone
		payerBirthday = strings.TrimSpace(req.Payer.Birthday)
		cachedUpstreamUserID = strings.TrimSpace(req.Payer.UpstreamUserID)
		// 优先上传平台统一格式用户编号（EU 前缀），缺省再回退商户原始用户号
		userID = firstNonEmpty(req.Payer.PlatformUserNo, req.Payer.UserID)
		if req.Payer.BillingAddress != nil {
			stateCode = strings.TrimSpace(req.Payer.BillingAddress.State)
			zipCode = strings.TrimSpace(req.Payer.BillingAddress.PostalCode)
		}
	}
	firstName, lastName := splitFullName(payerFull, payerFirst, payerLast)
	payerIP := strings.TrimSpace(req.ClientIP)
	if payerIP == "" {
		payerIP = "127.0.0.1"
	}
	if userID == "" {
		userID = req.OrderNo
	}
	amountStr := req.Amount.StringFixed(2)
	minorCents := req.Amount.Shift(2).Round(0).IntPart()

	skuURL := cfg.Domain
	if v := extraStr(req.Extra, "sku_url"); v != "" {
		skuURL = v
	}

	connInfo := map[string]any{
		"ip":           payerIP,
		"country":      country,
		"state":        stateCode,
		"zip_code":     zipCode,
		"media_source": firstNonEmpty(extraStr(req.Extra, "media_source"), "direct"),
	}
	if ua := firstNonEmpty(req.UserAgent, extraStr(req.Extra, "user_agent")); ua != "" {
		connInfo["user_agent"] = ua
	}
	for _, k := range []string{"uuid", "campaign", "mobile_app_version", "mobile_device_brand", "os", "language", "initial_country"} {
		if v := extraStr(req.Extra, k); v != "" {
			connInfo[k] = v
		}
	}

	acctCreateTime := a.nowUTC().UnixMilli()
	if v := int64FromAny(req.Extra["account_create_time"]); v > 0 {
		acctCreateTime = v
	}
	areaCode := firstNonEmpty(cleanDigits(extraStr(req.Extra, "area_code")), areaCodeByCountry(country))
	acctInfo := map[string]any{
		"merchant_user_id": userID,
		"create_time":      acctCreateTime,
		"role":             firstNonEmpty(extraStr(req.Extra, "account_role"), "PRIVATE"),
		"email":            strings.TrimSpace(payerEmail),
		"phone":            stripDialCode(cleanDigits(payerPhone), areaCode),
		"area_code":        areaCode,
		"first_name":       firstName,
		"last_name":        lastName,
	}
	if bd := firstNonEmpty(payerBirthday, extraStr(req.Extra, "birthday")); bd != "" {
		acctInfo["birthday"] = bd
	}
	if vip := intFromAny(req.Extra["vip_level"]); vip > 0 {
		acctInfo["vip_level"] = vip
	}

	var goodsInfos any
	if len(req.Goods) > 0 {
		items := make([]map[string]any, 0, len(req.Goods))
		for i, g := range req.Goods {
			qty := g.Quantity
			if qty <= 0 {
				qty = 1
			}
			priceStr := g.UnitPrice.StringFixed(2)
			if !g.UnitPrice.IsPositive() {
				priceStr = amountStr
			}
			items = append(items, map[string]any{
				"sku_id":   firstNonEmpty(g.SKU, fmt.Sprintf("sku_%d", i+1)),
				"sku_name": firstNonEmpty(g.Name, req.Subject, "goods"),
				"price":    priceStr,
				"num":      int(qty),
				"sku_desc": firstNonEmpty(req.Description, g.Name, "goods"),
				"sku_url":  firstNonEmpty(g.ImageURL, skuURL),
			})
		}
		goodsInfos = items
	} else if rawGoods, ok := req.Extra["goods_infos"]; ok && rawGoods != nil {
		goodsInfos = rawGoods
	} else {
		goodsInfos = []map[string]any{
			{
				"sku_id":   fmt.Sprintf("coin_%d", minorCents),
				"sku_name": firstNonEmpty(req.Subject, "coin"),
				"price":    amountStr,
				"num":      1,
				"sku_desc": firstNonEmpty(req.Description, "digital goods"),
				"sku_url":  skuURL,
			},
		}
	}

	payload := map[string]any{
		"platform_order_id": req.OrderNo,
		"order_type":        "RECHARGE",
		"amount":            amountStr,
		"currency":          currency,
		"payment_method":    pmCode,
		"return_url":        returnURL,
		"cancel_url":        cancelURL,
		"connection_info":   connInfo,
		"account_info":      acctInfo,
		"goods_infos":       goodsInfos,
	}
	// 透传官方可选风控/电商扩展字段（3DS 决策、折扣/运费/税费/数量、收货信息与归因）
	for _, k := range []string{"three_ds_action", "attribution_data", "discount_amount", "shipping_amount", "total_tax_amount", "quantity"} {
		if v := extraStr(req.Extra, k); v != "" {
			payload[k] = v
		}
	}
	if shipping, ok := req.Extra["shipping_infos"]; ok && shipping != nil {
		payload["shipping_infos"] = shipping
	}

	res, err := a.doPayinRequest(ctx, cred, cfg, "/up-apis/merchant/payment", payload)
	if err != nil {
		return nil, err
	}
	if res.Uncertain {
		return &adapter.PayinResponse{
			Status:    adapter.StatusUnknown,
			Error:     &adapter.NormalizedError{StdCode: "CHANNEL_TIMEOUT", Category: adapter.ErrCategoryChannel, IsFinalFail: false, AllowFailover: true, RawCode: strconv.Itoa(res.Code), RawMessage: res.Message},
			Transport: res.Transport,
		}, nil
	}
	if res.Code != 200 {
		return &adapter.PayinResponse{
			Status:    adapter.StatusFinalFail,
			Error:     normalizePayinError(res.Code, "", res.Message),
			Transport: res.Transport,
		}, nil
	}

	chOrderNo := strFromAny(res.Data["order_id"])
	payLink := strFromAny(res.Data["link"])
	upstreamUserID := firstNonEmpty(
		strFromAny(res.Data["customer_id"]),
		strFromAny(res.Data["user_id"]),
		strFromAny(res.Data["payer_id"]),
		cachedUpstreamUserID,
	)
	return &adapter.PayinResponse{
		ChannelOrderNo: chOrderNo,
		Status:         adapter.StatusPending,
		UpstreamUserID: upstreamUserID,
		Checkout: &adapter.CheckoutAction{
			Type:        adapter.ActionRedirectURL,
			RedirectURL: payLink,
		},
		Transport: res.Transport,
	}, nil
}

// QueryPayin 主动查询 PayPlus 代收订单详情（POST /up-apis/merchant/payment/detail）。
func (a *Adapter) QueryPayin(ctx context.Context, cred adapter.AccountCredentials, req adapter.QueryPayinRequest) (*adapter.PayinResponse, error) {
	if strings.TrimSpace(req.OrderNo) == "" && strings.TrimSpace(req.ChannelOrderNo) == "" {
		return nil, fmt.Errorf("%w: order_no or channel_order_no is required", adapter.ErrInvalidRequest)
	}
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{
		"platform_order_id": req.OrderNo,
		"order_id":          req.ChannelOrderNo,
	}
	res, err := a.doPayinRequest(ctx, cred, cfg, "/up-apis/merchant/payment/detail", payload)
	if err != nil {
		return nil, err
	}
	if res.Uncertain || res.Code != 200 {
		return &adapter.PayinResponse{
			ChannelOrderNo: req.ChannelOrderNo,
			Status:         adapter.StatusUnknown,
			Error:          &adapter.NormalizedError{StdCode: "CHANNEL_QUERY_FAILED", Category: adapter.ErrCategoryChannel, IsFinalFail: false, RawCode: strconv.Itoa(res.Code), RawMessage: res.Message},
			Transport:      res.Transport,
		}, nil
	}

	stdStatus, normErr := mapPayinStatus(intFromAny(res.Data["order_status"]), strFromAny(res.Data["fail_code"]), strFromAny(res.Data["fail_message"]))
	actualAmt, _ := decimalFromAny(res.Data["amount"])
	var paidAt *time.Time
	if ts := int64FromAny(res.Data["pay_time"]); ts > 0 {
		t := parseEpochTime(ts)
		paidAt = &t
	}

	return &adapter.PayinResponse{
		ChannelOrderNo: firstNonEmpty(strFromAny(res.Data["order_id"]), req.ChannelOrderNo),
		Status:         stdStatus,
		ActualAmount:   actualAmt,
		PaidAt:         paidAt,
		Error:          normErr,
		Transport:      res.Transport,
	}, nil
}

// CreateRefund 对一笔已支付成功的 PayPlus 代收订单发起全额退款申请（POST /up-apis/merchant/refund）。
// 按 PayPlus 官方文档规范：本接口仅返回退款申请是否受理（refund_status=1 -> StatusPending），
// 最终退款成功/失败结果以 PAYMENT.ORDER.REFUND 异步回调为准。
func (a *Adapter) CreateRefund(ctx context.Context, cred adapter.AccountCredentials, req adapter.RefundRequest) (*adapter.RefundResponse, error) {
	if strings.TrimSpace(req.OrderNo) == "" && strings.TrimSpace(req.ChannelOrderNo) == "" {
		return nil, fmt.Errorf("%w: order_no or channel_order_no is required for payplus refund", adapter.ErrInvalidRequest)
	}
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}

	payload := map[string]any{
		"refund_reason": sanitizeRefundReason(req.Reason),
	}
	if chNo := strings.TrimSpace(req.ChannelOrderNo); chNo != "" {
		payload["order_id"] = chNo
	}
	if ordNo := strings.TrimSpace(req.OrderNo); ordNo != "" {
		payload["platform_order_id"] = ordNo
	}

	res, err := a.doPayinRequest(ctx, cred, cfg, "/up-apis/merchant/refund", payload)
	if err != nil {
		return nil, err
	}
	if res.Uncertain {
		return &adapter.RefundResponse{
			Status:    adapter.StatusUnknown,
			Currency:  strings.ToUpper(strings.TrimSpace(req.Currency)),
			Error:     &adapter.NormalizedError{StdCode: "CHANNEL_TIMEOUT", Category: adapter.ErrCategoryChannel, IsFinalFail: false, RawCode: strconv.Itoa(res.Code), RawMessage: res.Message},
			Transport: res.Transport,
		}, nil
	}
	if res.Code != 200 {
		return &adapter.RefundResponse{
			Status:    adapter.StatusFinalFail,
			Currency:  strings.ToUpper(strings.TrimSpace(req.Currency)),
			Error:     normalizePayinError(res.Code, "", res.Message),
			Transport: res.Transport,
		}, nil
	}

	// 兼容解密后直接返回 {refund_status, refund_message} 或嵌套 {code, message, data:{refund_status, refund_message}} 两种形态
	inner := res.Data
	if nested, ok := res.Data["data"].(map[string]any); ok && len(nested) > 0 {
		if innerCode := intFromAny(res.Data["code"]); innerCode != 0 && innerCode != 200 {
			return &adapter.RefundResponse{
				Status:    adapter.StatusFinalFail,
				Currency:  strings.ToUpper(strings.TrimSpace(req.Currency)),
				Error:     normalizePayinError(innerCode, "", strFromAny(res.Data["message"])),
				Transport: res.Transport,
			}, nil
		}
		inner = nested
	}

	refundStatus := intFromAny(inner["refund_status"])
	refundMsg := strFromAny(inner["refund_message"])
	stdStatus := mapPayinRefundStatus(refundStatus)
	var normErr *adapter.NormalizedError
	if stdStatus == adapter.StatusFinalFail {
		normErr = &adapter.NormalizedError{
			StdCode:     "REFUND_REJECTED",
			Category:    adapter.ErrCategoryChannel,
			IsFinalFail: true,
			RawCode:     strconv.Itoa(refundStatus),
			RawMessage:  firstNonEmpty(refundMsg, "refund rejected"),
		}
	}

	return &adapter.RefundResponse{
		ChannelRefundNo: firstNonEmpty(strFromAny(inner["refund_id"]), req.ChannelOrderNo, req.RefundNo),
		Status:          stdStatus,
		RefundAmount:    req.Amount,
		Currency:        strings.ToUpper(strings.TrimSpace(req.Currency)),
		Error:           normErr,
		Transport:       res.Transport,
	}, nil
}

// QueryRefund PayPlus 官方代收文档未开放独立的退款查单 API（退款终态由 PAYMENT.ORDER.REFUND Webhook 推送）。
func (a *Adapter) QueryRefund(_ context.Context, _ adapter.AccountCredentials, _ adapter.QueryRefundRequest) (*adapter.RefundResponse, error) {
	return nil, fmt.Errorf("%w: payplus does not expose refund query API", adapter.ErrNotSupported)
}

// CreatePayout 发起 PayPlus 代付出款：
//   - 非 H5 方式先确保上游受益人建档（create -> 失败自动 query 反查），再按支付方式路由至对应 /rest/v2/payouts/* 接口；
//   - Apple Pay 走 /rest/v2/h5/session/create 返回 H5 领取链接与 Token；
//   - 严守代付资金安全铁律：网络超时/5xx/H5 未返回 Token 一律返回 UNKNOWN，绝不误判失败退回资金。
func (a *Adapter) CreatePayout(ctx context.Context, cred adapter.AccountCredentials, req adapter.PayoutRequest) (*adapter.PayoutResponse, error) {
	if strings.TrimSpace(req.OrderNo) == "" || !req.Amount.IsPositive() {
		return nil, fmt.Errorf("%w: order_no and positive amount are required", adapter.ErrInvalidRequest)
	}
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}

	country := strings.ToUpper(strings.TrimSpace(req.CountryCode))
	if country == "" {
		country = "US"
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "USD"
	}
	method := strings.ToUpper(strings.TrimSpace(req.MethodCode))
	bankCode := strings.ToUpper(strings.TrimSpace(req.Beneficiary.BankCode))
	accountNo := strings.TrimSpace(req.Beneficiary.AccountNo)
	payeeID := firstNonEmpty(
		req.Beneficiary.PlatformUserNo,
		extraStr(req.Extra, "payee_id"),
		extraStr(req.Extra, "member_id"),
		req.Beneficiary.UserID,
		req.Beneficiary.IdentifyNo,
		req.OrderNo,
	)

	// 1. Apple Pay / 综合 H5 走 H5 领取链接模式（/rest/v2/h5/session/create，采用两层 JSON 排名签名）
	if method == "APPLE_PAY" || method == "APPLE" || method == "US_APPLE" || method == "H5_CLAIM" {
		acctInfo := map[string]any{
			"payee_id": payeeID,
		}
		fn, ln := splitOptionalName(req.Beneficiary.AccountName)
		fn = firstNonEmpty(req.Beneficiary.FirstName, fn)
		ln = firstNonEmpty(req.Beneficiary.LastName, ln)
		if fn != "" {
			acctInfo["first_name"] = fn
			if ln != "" {
				acctInfo["last_name"] = ln
			}
		}
		if em := strings.TrimSpace(req.Beneficiary.Email); strings.Contains(em, "@") {
			acctInfo["email"] = em
		}
		if ph := formatH5Phone(req.Beneficiary.Phone, country); ph != "" {
			acctInfo["phone"] = ph
		}
		if bd := strings.TrimSpace(req.Beneficiary.Birthday); bd != "" {
			acctInfo["birthday"] = bd
		}
		for _, k := range []string{"birthday", "paypal_email", "card_number", "card_valid"} {
			if v := extraStr(req.Extra, k); v != "" {
				acctInfo[k] = v
			}
		}

		connInfo := map[string]any{
			"country": country,
		}
		if req.Beneficiary.Address != nil {
			if s := strings.TrimSpace(req.Beneficiary.Address.PostalCode); s != "" {
				connInfo["zip"] = s
			}
			if s := strings.TrimSpace(req.Beneficiary.Address.City); s != "" {
				connInfo["city"] = s
			}
			if s := strings.TrimSpace(req.Beneficiary.Address.State); s != "" {
				connInfo["state"] = s
			}
			if s := strings.TrimSpace(req.Beneficiary.Address.Street1); s != "" {
				connInfo["address"] = s
			}
		}
		for _, k := range []string{"ip", "language", "zip", "city", "state", "address"} {
			if v := extraStr(req.Extra, k); v != "" {
				connInfo[k] = v
			}
		}

		h5Args := map[string]any{
			"account_info":    acctInfo,
			"connection_info": connInfo,
			"amount":          json.Number(req.Amount.StringFixed(2)),
			"currency":        currency,
		}
		if pt := parseStringSlice(req.Extra["payout_types"]); len(pt) > 0 {
			h5Args["payout_types"] = pt
		} else if method == "APPLE_PAY" || method == "APPLE" || method == "US_APPLE" {
			h5Args["payout_types"] = []string{"APPLE_PAY"}
		}

		res, callErr := a.doPayoutRequest(ctx, cred, cfg, "/rest/v2/h5/session/create", h5Args, true)
		if callErr != nil {
			return nil, callErr
		}
		if res.Uncertain {
			return &adapter.PayoutResponse{
				Status:    adapter.StatusUnknown,
				Error:     &adapter.NormalizedError{StdCode: "CHANNEL_TIMEOUT", Category: adapter.ErrCategoryChannel, IsFinalFail: false, RawCode: strconv.Itoa(res.Code), RawMessage: res.Message},
				Transport: res.Transport,
			}, nil
		}
		if res.Code != 200 {
			return &adapter.PayoutResponse{
				Status:    adapter.StatusFinalFail,
				Error:     normalizePayoutError(res.Code, "", res.Message),
				Transport: res.Transport,
			}, nil
		}
		h5Token := strFromAny(res.DataMap["h5Token"])
		h5URL := strFromAny(res.DataMap["h5Url"])
		if h5Token == "" || h5URL == "" {
			return &adapter.PayoutResponse{
				Status:    adapter.StatusUnknown,
				Error:     &adapter.NormalizedError{StdCode: "CHANNEL_INCOMPLETE_RESPONSE", Category: adapter.ErrCategoryChannel, IsFinalFail: false, RawMessage: "missing h5Token or h5Url"},
				Transport: res.Transport,
			}, nil
		}
		h5UpstreamUserID := firstNonEmpty(
			strFromAny(res.DataMap["beneficiary_id"]),
			strFromAny(res.DataMap["payee_id"]),
			strFromAny(res.DataMap["customer_id"]),
			req.Beneficiary.UpstreamUserID,
		)
		return &adapter.PayoutResponse{
			Status:         adapter.StatusPending,
			ClaimToken:     h5Token,
			ClaimURL:       h5URL,
			Unclaimed:      true,
			UpstreamUserID: h5UpstreamUserID,
			Transport:      res.Transport,
		}, nil
	}

	// 2. 直付方式：优先复用 t_channel_user_binding 已缓存的上游受益人 ID（beneficiary_id），未命中时再调用上游建档/反查
	beneficiaryID := firstNonEmpty(req.Beneficiary.UpstreamUserID, extraStr(req.Extra, "beneficiary_id"))
	if beneficiaryID == "" {
		bid, bRes, bErr := a.ensureBeneficiary(ctx, cred, cfg, payeeID, country, req)
		if bErr != nil {
			return nil, bErr
		}
		if bid == "" {
			// 受益人建档尚未发起真实出款：若因网络异常则返回 UNKNOWN，否则明确拒绝（未动用渠道出款）
			st := adapter.StatusFinalFail
			isFinal := true
			if bRes != nil && bRes.Uncertain {
				st = adapter.StatusUnknown
				isFinal = false
			}
			var tm adapter.TransportMeta
			rawMsg := "failed to create or query payplus beneficiary"
			rawCode := ""
			if bRes != nil {
				tm = bRes.Transport
				rawCode = strconv.Itoa(bRes.Code)
				if bRes.Message != "" {
					rawMsg = bRes.Message
				}
			}
			return &adapter.PayoutResponse{
				Status:    st,
				Error:     &adapter.NormalizedError{StdCode: "BENEFICIARY_CREATE_FAILED", Category: adapter.ErrCategoryParam, IsFinalFail: isFinal, RawCode: rawCode, RawMessage: rawMsg},
				Transport: tm,
			}, nil
		}
		beneficiaryID = bid
	}

	// 3. 构造代付主体参数并路由至对应 PayPlus 代付端点
	args := map[string]any{
		"amount":         json.Number(req.Amount.StringFixed(2)),
		"currency":       currency,
		"reference_id":   req.OrderNo,
		"beneficiary_id": beneficiaryID,
		"timestamp":      a.nowUTC().Unix(),
	}

	var uri string
	switch {
	case method == "PAYPAL" || method == "US_PAYPAL":
		uri = "/rest/v2/payouts/paypal"
		args["paypal_email"] = accountNo
	case method == "ACH" || method == "US_ACH" || method == "BANK_TRANSFER" || bankCode == "ACH":
		// 银行账户出款（/rest/v2/payouts/bankTransfer）：按官方币种规范自动组装 USD/GBP/EUR 必填路由字段
		uri = "/rest/v2/payouts/bankTransfer"
		switch currency {
		case "EUR":
			args["iban"] = firstNonEmpty(extraStr(req.Extra, "iban"), accountNo)
		case "GBP":
			args["account_number"] = accountNo
			args["sort_code"] = firstNonEmpty(extraStr(req.Extra, "sort_code"), req.Beneficiary.RoutingCode, req.Beneficiary.IdentifyNo)
		default:
			args["account_number"] = accountNo
			args["routing_number"] = firstNonEmpty(req.Beneficiary.RoutingCode, extraStr(req.Extra, "routing_number"), req.Beneficiary.IdentifyNo)
		}
	case method == "BANK_CARD" || method == "BANK" || method == "CARD":
		uri = "/rest/v2/payouts/card"
		args["card_number"] = accountNo
		args["card_valid"] = firstNonEmpty(extraStr(req.Extra, "card_valid"), req.Beneficiary.IdentifyNo)
	case method == "CASH_APP" || method == "CASHAPP" || method == "US_CASH":
		uri = "/rest/v2/payouts/cashApp"
		tag := strings.TrimPrefix(accountNo, "$")
		if !cashAppTagRegex.MatchString(tag) {
			return &adapter.PayoutResponse{
				Status: adapter.StatusFinalFail,
				Error:  &adapter.NormalizedError{StdCode: "INVALID_CASHAPP_TAG", Category: adapter.ErrCategoryParam, IsFinalFail: true, RawMessage: "invalid cashapp tag format"},
			}, nil
		}
		args["cashapp_account"] = "$" + tag
	default:
		return nil, fmt.Errorf("%w: unsupported payplus payout method_code %q", adapter.ErrInvalidRequest, req.MethodCode)
	}

	res, callErr := a.doPayoutRequest(ctx, cred, cfg, uri, args, false)
	if callErr != nil {
		return nil, callErr
	}
	if res.Uncertain {
		return &adapter.PayoutResponse{
			Status:         adapter.StatusUnknown,
			UpstreamUserID: beneficiaryID,
			Error:          &adapter.NormalizedError{StdCode: "CHANNEL_TIMEOUT", Category: adapter.ErrCategoryChannel, IsFinalFail: false, RawCode: strconv.Itoa(res.Code), RawMessage: res.Message},
			Transport:      res.Transport,
		}, nil
	}
	if res.Code != 200 {
		return &adapter.PayoutResponse{
			Status:         adapter.StatusFinalFail,
			UpstreamUserID: beneficiaryID,
			Error:          normalizePayoutError(res.Code, "", res.Message),
			Transport:      res.Transport,
		}, nil
	}

	chOrderNo := strFromAny(res.DataMap["transaction_id"])
	rawStatus := strFromAny(res.DataMap["transaction_status"])
	stdStatus, normErr := mapPayoutStatus(rawStatus, "", strFromAny(res.DataMap["description"]))
	return &adapter.PayoutResponse{
		ChannelOrderNo: chOrderNo,
		Status:         stdStatus,
		UpstreamUserID: beneficiaryID,
		Error:          normErr,
		Transport:      res.Transport,
	}, nil
}

// QueryPayout 主动查询 PayPlus 代付订单状态（先查 /rest/v2/payouts/detail，若处理中/失败则联合查 /rest/v2/payouts/status 补全待领取/可取消与失败码）。
func (a *Adapter) QueryPayout(ctx context.Context, cred adapter.AccountCredentials, req adapter.QueryPayoutRequest) (*adapter.PayoutResponse, error) {
	refID := firstNonEmpty(extraStr(req.Extra, "claim_token"), req.OrderNo)
	if refID == "" && strings.TrimSpace(req.ChannelOrderNo) == "" {
		return nil, fmt.Errorf("%w: order_no, claim_token or channel_order_no is required", adapter.ErrInvalidRequest)
	}
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}

	args := map[string]any{
		"reference_id": refID,
		"timestamp":    a.nowUTC().Unix(),
	}
	if chNo := strings.TrimSpace(req.ChannelOrderNo); chNo != "" {
		args["transaction_id"] = chNo
	}

	detailRes, callErr := a.doPayoutRequest(ctx, cred, cfg, "/rest/v2/payouts/detail", args, false)
	if callErr != nil {
		return nil, callErr
	}
	if detailRes.Uncertain || detailRes.Code != 200 {
		return &adapter.PayoutResponse{
			ChannelOrderNo: req.ChannelOrderNo,
			Status:         adapter.StatusUnknown,
			Error:          &adapter.NormalizedError{StdCode: "CHANNEL_QUERY_FAILED", Category: adapter.ErrCategoryChannel, IsFinalFail: false, RawCode: strconv.Itoa(detailRes.Code), RawMessage: detailRes.Message},
			Transport:      detailRes.Transport,
		}, nil
	}

	chOrderNo := firstNonEmpty(strFromAny(detailRes.DataMap["transaction_id"]), req.ChannelOrderNo)
	amt, _ := decimalFromAny(detailRes.DataMap["amount"])
	feeAmt, _ := decimalFromAny(detailRes.DataMap["fee"])
	rawStatus := strFromAny(detailRes.DataMap["transaction_status"])
	stdStatus, normErr := mapPayoutStatus(rawStatus, "", strFromAny(detailRes.DataMap["description"]))

	resp := &adapter.PayoutResponse{
		ChannelOrderNo:  chOrderNo,
		Status:          stdStatus,
		Amount:          amt,
		FeeAmount:       feeAmt,
		Currency:        strings.ToUpper(strFromAny(detailRes.DataMap["currency"])),
		BankReferenceNo: strFromAny(detailRes.DataMap["payer_reference"]),
		Unclaimed:       strings.EqualFold(strFromAny(detailRes.DataMap["is_unclaimed"]), "true"),
		Cancelable:      strings.EqualFold(strFromAny(detailRes.DataMap["is_cancelable"]), "true"),
		Error:           normErr,
		Transport:       detailRes.Transport,
	}
	if stdStatus == adapter.StatusSuccess {
		resp.SuccessAmount = amt
		if t, ok := parseUTCTime(strFromAny(detailRes.DataMap["update_time"])); ok {
			resp.PaidAt = &t
		}
	}

	// 处理中或失败时联合查询 /rest/v2/payouts/status 补全最终状态、is_unclaimed/is_cancelable 与精确失败码
	if stdStatus == adapter.StatusPending || stdStatus == adapter.StatusFinalFail {
		statusArgs := map[string]any{
			"reference_id": refID,
			"timestamp":    a.nowUTC().Unix(),
		}
		if chOrderNo != "" {
			statusArgs["transaction_id"] = chOrderNo
		}
		if stRes, sErr := a.doPayoutRequest(ctx, cred, cfg, "/rest/v2/payouts/status", statusArgs, false); sErr == nil && !stRes.Uncertain && stRes.Code == 200 && len(stRes.DataMap) > 0 {
			if _, ok := stRes.DataMap["is_unclaimed"]; ok {
				resp.Unclaimed = strings.EqualFold(strFromAny(stRes.DataMap["is_unclaimed"]), "true")
			}
			if _, ok := stRes.DataMap["is_cancelable"]; ok {
				resp.Cancelable = strings.EqualFold(strFromAny(stRes.DataMap["is_cancelable"]), "true")
			}
			stRaw := strFromAny(stRes.DataMap["transaction_status"])
			failedCode := strFromAny(stRes.DataMap["failed_code"])
			failedMsg := strFromAny(stRes.DataMap["failed_message"])
			if stRaw != "" {
				mapped, mErr := mapPayoutStatus(stRaw, failedCode, failedMsg)
				resp.Status = mapped
				if mapped == adapter.StatusSuccess {
					resp.SuccessAmount = amt
					resp.Error = nil
				} else if mErr != nil {
					resp.Error = mErr
				}
			} else if failedCode != "" || failedMsg != "" {
				resp.Error = &adapter.NormalizedError{
					StdCode:     "PAYOUT_FAILED",
					Category:    adapter.ErrCategoryChannel,
					IsFinalFail: resp.Status == adapter.StatusFinalFail,
					RawCode:     failedCode,
					RawMessage:  failedMsg,
				}
			}
		}
	}
	return resp, nil
}

// CancelPayout 取消尚未被领取的可撤销 PayPlus PayPal 代付订单（POST /rest/v2/payouts/cancel）。
// 资金安全铁律：仅当上游明确返回 code=200 时才返回 Cancelled=true 与 StatusFinalFail；
// 遇到超时、HTTP 5xx 或 1001500（不可取消/取消异常）一律返回 Cancelled=false 且 StatusUnknown。
func (a *Adapter) CancelPayout(ctx context.Context, cred adapter.AccountCredentials, req adapter.CancelPayoutRequest) (*adapter.CancelPayoutResponse, error) {
	refID := firstNonEmpty(extraStr(req.Extra, "claim_token"), req.OrderNo)
	chOrderNo := strings.TrimSpace(req.ChannelOrderNo)
	if refID == "" && chOrderNo == "" {
		return nil, fmt.Errorf("%w: order_no or channel_order_no is required for payplus cancel payout", adapter.ErrInvalidRequest)
	}
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}

	args := map[string]any{
		"timestamp": a.nowUTC().UnixMilli(),
	}
	if chOrderNo != "" {
		args["transaction_id"] = chOrderNo
	}
	if refID != "" {
		args["reference_id"] = refID
	}

	res, callErr := a.doPayoutRequest(ctx, cred, cfg, "/rest/v2/payouts/cancel", args, false)
	if callErr != nil {
		return nil, callErr
	}
	if res.Uncertain {
		return &adapter.CancelPayoutResponse{
			ChannelOrderNo: chOrderNo,
			Status:         adapter.StatusUnknown,
			Cancelled:      false,
			Error:          normalizePayoutError(res.Code, "", res.Message),
			Transport:      res.Transport,
		}, nil
	}
	if res.Code != 200 {
		return &adapter.CancelPayoutResponse{
			ChannelOrderNo: chOrderNo,
			Status:         adapter.StatusPending,
			Cancelled:      false,
			Error:          normalizePayoutError(res.Code, "", res.Message),
			Transport:      res.Transport,
		}, nil
	}

	return &adapter.CancelPayoutResponse{
		ChannelOrderNo: chOrderNo,
		Status:         adapter.StatusFinalFail,
		Cancelled:      true,
		Transport:      res.Transport,
	}, nil
}

// GetPayoutReceipt PayPlus 暂未开放代付电子回执单 API。
func (a *Adapter) GetPayoutReceipt(_ context.Context, _ adapter.AccountCredentials, _ adapter.PayoutReceiptRequest) (*adapter.PayoutReceiptResponse, error) {
	return nil, fmt.Errorf("%w: payplus does not expose payout receipt API", adapter.ErrNotSupported)
}

// ParseCallback 解析 PayPlus 代收与代付异步通知：
//   - 代收（BizPayin）：处理支付完成/拒付/退款三类事件（IP 白名单已在 Dispatcher 统一强校验），回执 "success"；
//   - 代付（BizPayout）：强制校验 Authorization SHA-256 签名，支持 PAYOUT.ORDER.CREATE_CONFIRM 二次确认回调与终态回调。
func (a *Adapter) ParseCallback(_ context.Context, cred adapter.AccountCredentials, req adapter.CallbackRequest) (*adapter.CallbackResult, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(req.RawBody)) == 0 {
		return nil, fmt.Errorf("%w: empty callback body", adapter.ErrInvalidRequest)
	}

	// 回调场景（/webhook/{token}）不携带 biz_type 时，按 PayPlus 报文结构与 Authorization 头自动区分代收与代付通知
	if req.BizType == adapter.BizPayout || (req.BizType == 0 && isPayPlusPayoutCallback(req)) {
		return a.parsePayoutCallback(cfg, req)
	}
	return a.parsePayinCallback(req)
}

// isPayPlusPayoutCallback 在统一 /webhook/{token} 回调不携带业务方向时，根据 PayPlus 报文结构区分代付与代收通知：
// 代付通知顶层事件以 PAYOUT. 开头，或直接携带 reference_id / transaction_id（且无代收 data 包裹层）。
func isPayPlusPayoutCallback(req adapter.CallbackRequest) bool {
	var probe struct {
		Event         string         `json:"event"`
		Data          map[string]any `json:"data"`
		ReferenceID   string         `json:"reference_id"`
		TransactionID string         `json:"transaction_id"`
	}
	if err := json.Unmarshal(req.RawBody, &probe); err != nil {
		return headerGetFold(req.Headers, "Authorization") != ""
	}
	upperEvent := strings.ToUpper(strings.TrimSpace(probe.Event))
	if strings.HasPrefix(upperEvent, "PAYOUT.") {
		return true
	}
	if strings.HasPrefix(upperEvent, "PAYMENT.") || probe.Data != nil {
		return false
	}
	return strings.TrimSpace(probe.ReferenceID) != "" ||
		strings.TrimSpace(probe.TransactionID) != "" ||
		headerGetFold(req.Headers, "Authorization") != ""
}

func (a *Adapter) parsePayinCallback(req adapter.CallbackRequest) (*adapter.CallbackResult, error) {
	dec := json.NewDecoder(bytes.NewReader(req.RawBody))
	dec.UseNumber()
	var body struct {
		Event           string         `json:"event"`
		EventDetailName string         `json:"event_detail_name"`
		Data            map[string]any `json:"data"`
	}
	if err := dec.Decode(&body); err != nil || body.Data == nil {
		return nil, fmt.Errorf("%w: invalid payplus payin callback json", adapter.ErrWebhookSignInvalid)
	}

	event := strings.TrimSpace(body.Event)
	detailName := strings.TrimSpace(body.EventDetailName)
	data := body.Data
	amt, _ := decimalFromAny(data["amount"])
	res := &adapter.CallbackResult{
		VerifyStatus:   adapter.VerifyPassed,
		BizType:        adapter.BizPayin,
		EventType:      event,
		OrderNo:        strFromAny(data["platform_order_id"]),
		ChannelOrderNo: strFromAny(data["order_id"]),
		Amount:         amt,
		ActualAmount:   amt,
		Currency:       strings.ToUpper(strFromAny(data["currency"])),
		AckHTTPStatus:  http.StatusOK,
		AckBody:        "success",
		AckContentType: "text/plain; charset=utf-8",
	}

	switch {
	case event == "PAYMENT.CAPTURE.COMPLETED" && (detailName == "payment_captured" || detailName == "payment_declined" || detailName == "payment_canceled"):
		st, normErr := mapPayinStatus(intFromAny(data["order_status"]), strFromAny(data["error_code"]), strFromAny(data["error_message"]))
		if detailName == "payment_canceled" && st == adapter.StatusPending {
			st = adapter.StatusFinalFail
		}
		res.Status = st
		if st == adapter.StatusSuccess {
			res.SuccessAmount = amt
		}
		if normErr != nil {
			res.RawCode = normErr.RawCode
			res.RawMessage = normErr.RawMessage
		}
		cardNo := strFromAny(data["card_number"])
		if cardNo != "" {
			// PCI DSS 6+4 兜底强制截断：防止上游返回 8+4 或明文卡号透传落库
			res.CardMasked = mask.SanitizeCardMasked(cardNo)
		}
		if _, ok := data["threeds_status"]; ok {
			ts3ds := intFromAny(data["threeds_status"])
			if ts3ds == 1 || ts3ds == 5 {
				v := ts3ds == 1
				res.Is3DS = &v
			}
		}
		if ts := int64FromAny(data["transaction_time"]); ts > 0 {
			t := parseEpochTime(ts)
			res.PaidAt = &t
		}

	case event == "PAYMENT.ORDER.REFUND":
		res.BizType = adapter.BizRefund
		refStatus := intFromAny(data["refund_status"])
		res.Status = mapPayinRefundStatus(refStatus)
		res.RawCode = strconv.Itoa(refStatus)
		res.RawMessage = strFromAny(data["refund_reason"])
		if res.Status == adapter.StatusSuccess {
			res.SuccessAmount = amt
		}
		if ts := int64FromAny(data["refund_timestamp"]); ts > 0 {
			t := parseEpochTime(ts)
			res.PaidAt = &t
		}

	case event == "PAYMENT.PRE.CHARGEBACK":
		res.BizType = adapter.BizDispute
		res.Status = adapter.StatusPending
		if ts := int64FromAny(data["pre_chargeback_timestamp"]); ts > 0 {
			t := parseEpochTime(ts)
			res.PaidAt = &t
		}

	case event == "PAYMENT.DISPUTE.DISPUTED":
		res.BizType = adapter.BizDispute
		res.Status = adapter.StatusSuccess
		res.RawMessage = strFromAny(data["reason"])
		if ts := int64FromAny(data["dispute_timestamp"]); ts > 0 {
			t := parseEpochTime(ts)
			res.PaidAt = &t
		}

	case event == "PAYMENT.FRAUD.FRAUD":
		res.BizType = adapter.BizDispute
		res.Status = adapter.StatusSuccess
		if ts := int64FromAny(data["fraud_timestamp"]); ts > 0 {
			t := parseEpochTime(ts)
			res.PaidAt = &t
		}

	default:
		res.Status = adapter.StatusPending
	}
	return res, nil
}

func (a *Adapter) parsePayoutCallback(cfg Config, req adapter.CallbackRequest) (*adapter.CallbackResult, error) {
	apiKey := cfg.effectivePayoutAPIKey()
	authHeader := headerGetFold(req.Headers, "Authorization")
	if !VerifyPayoutCallbackSignature(req.RawBody, authHeader, apiKey) {
		return &adapter.CallbackResult{
			VerifyStatus:   adapter.VerifySignFailed,
			BizType:        adapter.BizPayout,
			AckHTTPStatus:  http.StatusUnauthorized,
			AckBody:        "unauthorized",
			AckContentType: "text/plain; charset=utf-8",
		}, fmt.Errorf("%w: payplus payout authorization signature mismatch", adapter.ErrWebhookSignInvalid)
	}

	dec := json.NewDecoder(bytes.NewReader(req.RawBody))
	dec.UseNumber()
	var body map[string]any
	if err := dec.Decode(&body); err != nil {
		return nil, fmt.Errorf("%w: invalid payplus payout callback json", adapter.ErrWebhookSignInvalid)
	}

	eventID := strings.TrimSpace(strFromAny(body["event"]))
	refID := strFromAny(body["reference_id"])
	chOrderNo := strFromAny(body["transaction_id"])
	// 官方文档：PAID / PAYOUT.ORDER.CREATED 使用 payout_currency + payout_amount + payout_fee；
	// PAYOUT.ORDER.CREATE_CONFIRM 使用 currency + amount
	ccy := strings.ToUpper(firstNonEmpty(strFromAny(body["payout_currency"]), strFromAny(body["currency"])))
	payoutAmt, _ := decimalFromAny(firstNonEmpty(strFromAny(body["payout_amount"]), strFromAny(body["amount"])))
	feeAmt, _ := decimalFromAny(body["payout_fee"])

	// 特殊流程：H5 领取链接代付的「商户二次确认回调」
	if eventID == "PAYOUT.ORDER.CREATE_CONFIRM" {
		return &adapter.CallbackResult{
			VerifyStatus:   adapter.VerifyPassed,
			BizType:        adapter.BizPayout,
			EventType:      eventID,
			IsConfirm:      true,
			ClaimToken:     refID,
			ChannelOrderNo: chOrderNo,
			Status:         adapter.StatusPending,
			Amount:         payoutAmt,
			Currency:       ccy,
			AckHTTPStatus:  http.StatusOK,
			AckBody:        "success",
			AckContentType: "text/plain; charset=utf-8",
		}, nil
	}

	rawStatus := strFromAny(body["status"])
	failedCode := strFromAny(body["failed_code"])
	failedMsg := firstNonEmpty(strFromAny(body["failed_message"]), strFromAny(body["msg"]))
	if eventID == "PAYOUT.ORDER.CREATE_FAILED" && rawStatus == "" {
		rawStatus = "REJECTED"
	}
	stdStatus, _ := mapPayoutStatus(rawStatus, failedCode, failedMsg)

	res := &adapter.CallbackResult{
		VerifyStatus:   adapter.VerifyPassed,
		BizType:        adapter.BizPayout,
		EventType:      eventID,
		OrderNo:        refID,
		ClaimToken:     refID,
		ChannelOrderNo: chOrderNo,
		Status:         stdStatus,
		Amount:         payoutAmt,
		FeeAmount:      feeAmt,
		Currency:       ccy,
		RawCode:        firstNonEmpty(failedCode, rawStatus),
		RawMessage:     failedMsg,
		AckHTTPStatus:  http.StatusOK,
		AckBody:        "success",
		AckContentType: "text/plain; charset=utf-8",
	}
	if stdStatus == adapter.StatusSuccess {
		res.SuccessAmount = payoutAmt
	}
	return res, nil
}

// QueryBalance 查询 PayPlus 通道余额：
//   - 若显式指定 wallet_scope="payout" 或仅配置代付凭据（无 client_id/public_key），走 /rest/v1/payouts/balance/query；
//   - 否则走代收钱包余额接口 /up-apis/merchant/getWalletBalance。
func (a *Adapter) QueryBalance(ctx context.Context, cred adapter.AccountCredentials, req adapter.BalanceRequest) (*adapter.BalanceResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	ccy := strings.ToUpper(strings.TrimSpace(req.Currency))
	if ccy == "" {
		ccy = "USD"
	}

	scope := strings.ToLower(extraStr(req.Extra, "wallet_scope"))
	usePayout := scope == "payout" || (scope != "payin" && (cfg.ClientID == "" || cfg.PublicKey == ""))
	now := a.nowUTC()

	if usePayout {
		res, callErr := a.doPayoutRequest(ctx, cred, cfg, "/rest/v1/payouts/balance/query", map[string]any{
			"timestamp": now.Unix(),
		}, false)
		if callErr != nil {
			return nil, callErr
		}
		if res.Uncertain || res.Code != 200 {
			return nil, fmt.Errorf("payplus payout balance query failed: code=%d msg=%s", res.Code, res.Message)
		}
		var rows []map[string]any
		dec := json.NewDecoder(bytes.NewReader(res.RawData))
		dec.UseNumber()
		_ = dec.Decode(&rows)

		bal := decimal.Zero
		for _, r := range rows {
			if strings.EqualFold(strFromAny(r["currency"]), ccy) {
				// PayPlus 官方余额接口字段为 amount，同时向后兼容 balance 字段名
				bal, _ = decimalFromAny(firstNonEmpty(strFromAny(r["amount"]), strFromAny(r["balance"])))
				break
			}
		}
		return &adapter.BalanceResponse{
			Currency:  ccy,
			Total:     bal,
			Available: bal,
			Frozen:    decimal.Zero,
			Unsettled: decimal.Zero,
			UpdatedAt: &now,
			Transport: res.Transport,
		}, nil
	}

	res, callErr := a.doPayinRequest(ctx, cred, cfg, "/up-apis/merchant/getWalletBalance", map[string]any{
		"currency": []string{ccy},
	})
	if callErr != nil {
		return nil, callErr
	}
	if res.Uncertain || res.Code != 200 {
		return nil, fmt.Errorf("payplus payin balance query failed: code=%d msg=%s", res.Code, res.Message)
	}

	bal := decimal.Zero
	if rawList, ok := res.Data["currency_wallet"].([]any); ok {
		for _, item := range rawList {
			if m, ok := item.(map[string]any); ok && strings.EqualFold(strFromAny(m["currency"]), ccy) {
				bal, _ = decimalFromAny(m["total_balance"])
				break
			}
		}
	}
	return &adapter.BalanceResponse{
		Currency:  ccy,
		Total:     bal,
		Available: bal,
		Frozen:    decimal.Zero,
		Unsettled: decimal.Zero,
		UpdatedAt: &now,
		Transport: res.Transport,
	}, nil
}

// ensureBeneficiary 创建 PayPlus 受益人；若返回已存在等失败自动回退调用 /rest/v2/beneficiaries/query 反查 beneficiary_id。
func (a *Adapter) ensureBeneficiary(
	ctx context.Context,
	cred adapter.AccountCredentials,
	cfg Config,
	payeeID, country string,
	req adapter.PayoutRequest,
) (string, *payoutAPIResult, error) {
	firstName, lastName := splitFullName(req.Beneficiary.AccountName, req.Beneficiary.FirstName, req.Beneficiary.LastName)
	if len(firstName) < 3 {
		firstName = firstName + firstName + "x"
	}
	if len(lastName) < 3 {
		lastName = lastName + lastName + "x"
	}
	email := strings.TrimSpace(req.Beneficiary.Email)
	if !strings.Contains(email, "@") {
		if strings.Contains(req.Beneficiary.AccountNo, "@") {
			email = strings.TrimSpace(req.Beneficiary.AccountNo)
		} else {
			email = strings.ToLower(firstName) + "@example.com"
		}
	}
	var addrZip, addrCity, addrState, addrStreet string
	if req.Beneficiary.Address != nil {
		addrZip = req.Beneficiary.Address.PostalCode
		addrCity = req.Beneficiary.Address.City
		addrState = req.Beneficiary.Address.State
		addrStreet = req.Beneficiary.Address.Street1
	}
	localPhone := stripDialCode(cleanDigits(req.Beneficiary.Phone), areaCodeByCountry(country))
	createArgs := map[string]any{
		"payee_id":   payeeID,
		"language":   "en",
		"country":    country,
		"phone":      firstNonEmpty(localPhone, "4155550100"),
		"birthdate":  firstNonEmpty(req.Beneficiary.Birthday, extraStr(req.Extra, "birthdate"), "1990-01-01"),
		"email":      email,
		"first_name": firstName,
		"last_name":  lastName,
		"zip":        firstNonEmpty(addrZip, extraStr(req.Extra, "zip"), "10001"),
		"city":       firstNonEmpty(addrCity, extraStr(req.Extra, "city"), "New York"),
		"state":      firstNonEmpty(addrState, extraStr(req.Extra, "state"), "NY"),
		"address":    firstNonEmpty(addrStreet, extraStr(req.Extra, "address"), "100 Main St"),
		"timestamp":  a.nowUTC().Unix(),
	}

	cRes, err := a.doPayoutRequest(ctx, cred, cfg, "/rest/v2/beneficiaries/create", createArgs, false)
	if err != nil {
		return "", nil, err
	}
	if !cRes.Uncertain && cRes.Code == 200 {
		if bid := strFromAny(cRes.DataMap["beneficiary_id"]); bid != "" {
			return bid, cRes, nil
		}
	}

	// 幂等回退反查已存在的受益人记录
	qRes, err := a.doPayoutRequest(ctx, cred, cfg, "/rest/v2/beneficiaries/query", map[string]any{
		"payee_id":  payeeID,
		"timestamp": a.nowUTC().Unix(),
	}, false)
	if err != nil {
		return "", nil, err
	}
	if !qRes.Uncertain && qRes.Code == 200 {
		if bid := strFromAny(qRes.DataMap["beneficiary_id"]); bid != "" {
			return bid, qRes, nil
		}
	}
	return "", qRes, nil
}

func (a *Adapter) nowUTC() time.Time {
	if a.nowFunc != nil {
		return a.nowFunc().UTC()
	}
	return time.Now().UTC()
}

// mapPayinStatus 按 PayPlus 官方代收 order_status 枚举归一化：
// 1=待支付/支付中, 3=支付成功, 4=支付失败, 10=支付超时, 11=风控拦截, 12=pending/冻结。
func mapPayinStatus(state int, failCode, failMsg string) (adapter.StandardStatus, *adapter.NormalizedError) {
	switch state {
	case 3:
		return adapter.StatusSuccess, nil
	case 4:
		if strings.TrimSpace(failCode) != "" {
			return adapter.StatusFinalFail, normalizePayinError(0, failCode, failMsg)
		}
		return adapter.StatusFinalFail, &adapter.NormalizedError{
			StdCode:       "PAYMENT_FAILED",
			Category:      adapter.ErrCategoryUser,
			IsFinalFail:   true,
			AllowFailover: true,
			RawCode:       "4",
			RawMessage:    firstNonEmpty(failMsg, "payment failed"),
		}
	case 10:
		return adapter.StatusFinalFail, &adapter.NormalizedError{
			StdCode:       "ORDER_EXPIRED",
			Category:      adapter.ErrCategoryUser,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       firstNonEmpty(failCode, "10"),
			RawMessage:    firstNonEmpty(failMsg, "payment expired"),
		}
	case 11:
		return adapter.StatusFinalFail, &adapter.NormalizedError{
			StdCode:       "RISK_REJECTED",
			Category:      adapter.ErrCategoryRisk,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       firstNonEmpty(failCode, "11"),
			RawMessage:    firstNonEmpty(failMsg, "risk rejected"),
		}
	default:
		return adapter.StatusPending, nil
	}
}

// mapPayinRefundStatus 按 PayPlus 官方 refund_status 枚举归一化：
// 0=其他方式已发起, 1=申请退款, 20=申请中, 30=渠道处理中 -> StatusPending；
// 3=退款成功 -> StatusSuccess；2=申请失败, 4=退款失败, 5=取消退款 -> StatusFinalFail。
func mapPayinRefundStatus(state int) adapter.StandardStatus {
	switch state {
	case 3:
		return adapter.StatusSuccess
	case 2, 4, 5:
		return adapter.StatusFinalFail
	default:
		return adapter.StatusPending
	}
}

func mapPayoutStatus(state, failCode, failMsg string) (adapter.StandardStatus, *adapter.NormalizedError) {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "PAID":
		return adapter.StatusSuccess, nil
	case "REJECTED":
		return adapter.StatusFinalFail, &adapter.NormalizedError{
			StdCode:     "PAYOUT_REJECTED",
			Category:    adapter.ErrCategoryChannel,
			IsFinalFail: true,
			RawCode:     firstNonEmpty(failCode, "REJECTED"),
			RawMessage:  firstNonEmpty(failMsg, "payout rejected"),
		}
	case "REFUNDED":
		return adapter.StatusFinalFail, &adapter.NormalizedError{
			StdCode:     "PAYOUT_REFUNDED",
			Category:    adapter.ErrCategoryChannel,
			IsFinalFail: true,
			RawCode:     firstNonEmpty(failCode, "REFUNDED"),
			RawMessage:  firstNonEmpty(failMsg, "payout refunded"),
		}
	default:
		return adapter.StatusPending, nil
	}
}

func splitFullName(full, first, last string) (string, string) {
	f := strings.TrimSpace(first)
	l := strings.TrimSpace(last)
	if f != "" && l != "" {
		return f, l
	}
	parts := strings.Fields(strings.TrimSpace(full))
	if len(parts) == 0 {
		return "User", "Payer"
	}
	if len(parts) == 1 {
		return parts[0], parts[0]
	}
	return strings.Join(parts[:len(parts)-1], " "), parts[len(parts)-1]
}

func cleanDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func extraStr(extra map[string]any, key string) string {
	if len(extra) == 0 {
		return ""
	}
	return strFromAny(extra[key])
}

func intFromAny(v any) int {
	return int(int64FromAny(v))
}

func int64FromAny(v any) int64 {
	switch t := v.(type) {
	case json.Number:
		n, _ := t.Int64()
		return n
	case int:
		return int64(t)
	case int64:
		return t
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		return n
	default:
		return 0
	}
}

func decimalFromAny(v any) (decimal.Decimal, error) {
	s := strFromAny(v)
	if s == "" {
		return decimal.Zero, nil
	}
	return decimal.NewFromString(s)
}

func parseEpochTime(ts int64) time.Time {
	// 超过 10^12 视为毫秒时间戳，否则视为秒时间戳
	if ts > 1_000_000_000_000 {
		return time.UnixMilli(ts).UTC()
	}
	return time.Unix(ts, 0).UTC()
}

func headerGetFold(headers http.Header, key string) string {
	if headers == nil {
		return ""
	}
	if v := headers.Get(key); v != "" {
		return v
	}
	for k, vals := range headers {
		if strings.EqualFold(k, key) && len(vals) > 0 {
			return vals[0]
		}
	}
	return ""
}
