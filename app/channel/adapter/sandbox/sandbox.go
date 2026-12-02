package sandbox

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/pkg/mask"
)

// 编译期接口契约断言：确保沙盒适配器完整实现核心接口及三大可选扩展接口。
var (
	_ adapter.ChannelAdapter   = (*Adapter)(nil)
	_ adapter.PreauthAdapter   = (*Adapter)(nil)
	_ adapter.ReconcileAdapter = (*Adapter)(nil)
	_ adapter.QuoteAdapter     = (*Adapter)(nil)
)

// defaultInitialBalance 为未指定初始余额的币种提供的默认沙盒可用余额。
var defaultInitialBalance = decimal.NewFromInt(1000000)

// defaultFXRates 提供美元对主流海外本地币种的确定性沙盒参考汇率（零 float64）。
var defaultFXRates = map[string]string{
	"USD:BRL": "5.4500",
	"USD:INR": "84.2000",
	"USD:IDR": "15850.0000",
	"USD:PHP": "57.8000",
	"USD:THB": "34.6000",
	"USD:VND": "25350.0000",
	"USD:NGN": "1620.0000",
	"USD:MXN": "19.8500",
	"USD:TRY": "34.3000",
	"USD:EUR": "0.9200",
	"USD:GBP": "0.7850",
	"USD:MYR": "4.4200",
}

type sandboxPayin struct {
	OrderNo        string
	ChannelOrderNo string
	MethodCode     string
	Currency       string
	Amount         decimal.Decimal
	ActualAmount   decimal.Decimal
	FeeAmount      decimal.Decimal
	Status         adapter.StandardStatus
	Preauth        bool
	Captured       bool
	Voided         bool
	RefundedTotal  decimal.Decimal
	FX             *adapter.FXInfo
	Checkout       *adapter.CheckoutAction
	CardMasked     string
	PaymentToken   string
	Is3DS          *bool
	PaidAt         *time.Time
	CreatedAt      time.Time
	Err            *adapter.NormalizedError
}

type sandboxRefund struct {
	RefundNo         string
	ChannelRefundNo  string
	OrderNo          string
	ChannelOrderNo   string
	Currency         string
	Amount           decimal.Decimal
	FeeAmount        decimal.Decimal
	Status           adapter.StandardStatus
	PaymentReference string
	RefundedAt       *time.Time
	Err              *adapter.NormalizedError
}

type sandboxPayout struct {
	OrderNo         string
	ChannelOrderNo  string
	MethodCode      string
	Currency        string
	Amount          decimal.Decimal
	SuccessAmount   decimal.Decimal
	FailedAmount    decimal.Decimal
	FeeAmount       decimal.Decimal
	Status          adapter.StandardStatus
	BankReferenceNo string
	ClaimURL        string
	ClaimToken      string
	Unclaimed       bool
	Cancelable      bool
	Beneficiary     adapter.BeneficiaryInfo
	Purpose         string
	PaidAt          *time.Time
	CreatedAt       time.Time
	Err             *adapter.NormalizedError
}

type sandboxBalance struct {
	Available decimal.Decimal
	Frozen    decimal.Decimal
	Unsettled decimal.Decimal
}

// Adapter 实现全场景内存状态机沙盒渠道适配器（sandbox_psp），支持并发安全读写。
type Adapter struct {
	mu               sync.RWMutex
	nowFunc          func() time.Time
	payins           map[string]*sandboxPayin
	payinByChannelNo map[string]string
	refunds          map[string]*sandboxRefund
	refundByChNo     map[string]string
	payouts          map[string]*sandboxPayout
	payoutByChNo     map[string]string
	balances         map[string]*sandboxBalance
}

// New 创建沙盒测试通道适配器实例。
func New() *Adapter {
	return &Adapter{
		nowFunc:          func() time.Time { return time.Now().UTC() },
		payins:           make(map[string]*sandboxPayin),
		payinByChannelNo: make(map[string]string),
		refunds:          make(map[string]*sandboxRefund),
		refundByChNo:     make(map[string]string),
		payouts:          make(map[string]*sandboxPayout),
		payoutByChNo:     make(map[string]string),
		balances:         make(map[string]*sandboxBalance),
	}
}

// Reset 清空沙盒内存中的全部订单与余额状态，便于自动化测试用例间快速隔离。
func (a *Adapter) Reset() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.payins = make(map[string]*sandboxPayin)
	a.payinByChannelNo = make(map[string]string)
	a.refunds = make(map[string]*sandboxRefund)
	a.refundByChNo = make(map[string]string)
	a.payouts = make(map[string]*sandboxPayout)
	a.payoutByChNo = make(map[string]string)
	a.balances = make(map[string]*sandboxBalance)
}

// SetBalance 手动设置沙盒中指定币种的四维账户余额（供测试余额不足或资金流转校验使用）。
func (a *Adapter) SetBalance(currency string, available, frozen, unsettled decimal.Decimal) {
	ccy := normalizeCurrency(currency)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.balances[ccy] = &sandboxBalance{
		Available: available,
		Frozen:    frozen,
		Unsettled: unsettled,
	}
}

// Code 返回沙盒适配器固定编码 "sandbox_psp"。
func (a *Adapter) Code() string { return AdapterCode }

// Metadata 返回沙盒通道的静态元数据与完整能力声明矩阵。
func (a *Adapter) Metadata() adapter.ChannelMetadata {
	return adapter.ChannelMetadata{
		Code:        AdapterCode,
		Name:        "TradeGo Sandbox PSP",
		ChannelType: adapter.ChannelTypeSandbox,
		Description: "内置全场景沙盒测试通道，支持状态机记忆、魔术金额/显式场景触发、预授权、代付取消、多形态回执单与 HMAC 签名回调",
		Capabilities: adapter.ChannelCapabilities{
			SupportsPayin:         true,
			SupportsPayout:        true,
			SupportsPayoutCancel:  true,
			SupportsPayoutReceipt: true,
			SupportsRefund:        true,
			SupportsPreauth:       true,
			SupportsPartialPayin:  true,
			SupportsOverpaid:      true,
			SupportsPartialPayout: true,
			SupportsBalance:       true,
			SupportsReconcile:     true,
			SupportsQuote:         true,
			SupportsUSDWrapping:   true,
		},
		SupportedMethods: []string{
			"CARD", "PIX", "GCASH", "UPI", "VA", "BANK_TRANSFER", "EWALLET", "APPLE_PAY", "GOOGLE_PAY", "H5_CLAIM",
		},
		SupportedCurrencies: []string{"*"},
		SupportedCountries:  []string{"*"},
		ConfigSchema: []adapter.ConfigFieldSpec{
			{
				Key:          "merchant_id",
				Name:         "沙盒商户号",
				FieldType:    adapter.FieldTypeText,
				Required:     false,
				Secret:       false,
				Display:      true,
				DefaultValue: defaultMerchantID,
				Description:  "沙盒环境标识商户号，留空时自动沿用 t_channel_account.mid 或默认值",
			},
			{
				Key:         "api_key",
				Name:        "沙盒 API 密钥",
				FieldType:   adapter.FieldTypePassword,
				Required:    true,
				Secret:      true,
				Display:     true,
				Description: "模拟上游出站鉴权 API Key（保存时自动加密写入 credentials_ciphertext）",
			},
			{
				Key:         "webhook_secret",
				Name:        "回调签名密钥",
				FieldType:   adapter.FieldTypePassword,
				Required:    true,
				Secret:      true,
				Display:     true,
				Description: "用于 HMAC-SHA256 回调验签的密钥（保存时自动加密写入 credentials_ciphertext）",
			},
			{
				Key:          "enable_magic_amount",
				Name:         "启用魔术金额尾数触发",
				FieldType:    adapter.FieldTypeBool,
				Required:     false,
				Secret:       false,
				Display:      true,
				DefaultValue: "true",
				Description:  "开启后支持 .01成功/.02 3DS/.03失败/.04部分成功/.05超额/.99超时UNKNOWN",
			},
			{
				Key:          "simulated_delay_ms",
				Name:         "模拟上游延迟(ms)",
				FieldType:    adapter.FieldTypeInt,
				Required:     false,
				Secret:       false,
				Display:      true,
				DefaultValue: "0",
				Description:  "模拟网络延迟毫秒数，用于测试慢响应告警与超时降级",
			},
			{
				Key:          "clock_skew_seconds",
				Name:         "回调防重放窗口(秒)",
				FieldType:    adapter.FieldTypeInt,
				Required:     false,
				Secret:       false,
				Display:      true,
				DefaultValue: "300",
				Description:  "允许的回调时间戳最大偏移秒数",
			},
			{
				Key:         "initial_balances",
				Name:        "初始币种余额(JSON)",
				FieldType:   adapter.FieldTypeJSON,
				Required:    false,
				Secret:      false,
				Display:     true,
				Description: "可选 JSON 映射，例如 {\"USD\":\"50000.00\",\"BRL\":\"100000.00\"}",
			},
		},
		TradeWays: []adapter.TradeWaySpec{
			{BizType: adapter.BizPayin, MethodCode: "CARD", Name: "沙盒-国际信用卡", DisplayName: "Credit / Debit Card"},
			{BizType: adapter.BizPayin, MethodCode: "PIX", Name: "沙盒-巴西PIX扫码", DisplayName: "PIX QR"},
			{BizType: adapter.BizPayin, MethodCode: "VA", Name: "沙盒-虚拟账户VA", DisplayName: "Virtual Account"},
			{BizType: adapter.BizPayin, MethodCode: "EWALLET", Name: "沙盒-电子钱包", DisplayName: "E-Wallet"},
			{BizType: adapter.BizPayout, MethodCode: "BANK_TRANSFER", Name: "沙盒-银行代付", DisplayName: "Bank Transfer"},
			{BizType: adapter.BizPayout, MethodCode: "PIX", Name: "沙盒-PIX代付", DisplayName: "PIX Payout"},
			{BizType: adapter.BizPayout, MethodCode: "H5_CLAIM", Name: "沙盒-H5领取型代付", DisplayName: "Claim Payout", RequiresClaimLink: true},
		},
	}
}

// CreatePayin 模拟发起上游代收下单，支持多种收银台形态、预授权、跨币种换汇及全异常场景模拟。
func (a *Adapter) CreatePayin(ctx context.Context, cred adapter.AccountCredentials, req adapter.PayinRequest) (*adapter.PayinResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.OrderNo) == "" || req.Amount.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: payin order_no and positive amount required", adapter.ErrInvalidRequest)
	}
	if err := simulateDelay(ctx, cfg.SimulatedDelayMs); err != nil {
		return &adapter.PayinResponse{
			Status:   adapter.StatusUnknown,
			Amount:   req.Amount,
			Currency: normalizeCurrency(req.Currency),
			Error:    timeoutNormalizedError("context canceled during payin"),
			Transport: buildTransportMeta("/sandbox/v1/payin/create", cfg.APIKey, 0, cfg.SimulatedDelayMs,
				map[string]any{"order_no": req.OrderNo, "amount": req.Amount.String(), "api_key": cfg.APIKey},
				map[string]any{"error": err.Error()}),
		}, nil
	}

	now := a.nowFunc()
	ccy := normalizeCurrency(req.Currency)
	method := strings.ToUpper(strings.TrimSpace(req.MethodCode))
	if method == "" {
		method = "CARD"
	}
	scenario := ResolveScenario(req.Extra, req.Amount, cfg.MagicAmountEnabled())
	chOrderNo := "SBX_PI_" + req.OrderNo

	// 模拟超时场景：严守资金安全铁律，必须返回 StatusUnknown 且 IsFinalFail=false
	if scenario == ScenarioTimeoutUnknown {
		normErr := timeoutNormalizedError("simulated upstream timeout on payin create")
		respPayload := map[string]any{"code": normErr.RawCode, "message": normErr.RawMessage, "status": string(adapter.StatusUnknown)}
		return &adapter.PayinResponse{
			ChannelOrderNo: chOrderNo,
			Status:         adapter.StatusUnknown,
			Amount:         req.Amount,
			Currency:       ccy,
			Error:          normErr,
			Transport: buildTransportMeta("/sandbox/v1/payin/create", cfg.APIKey, http.StatusGatewayTimeout, maxInt64(cfg.SimulatedDelayMs, 1500),
				buildPayinReqAudit(cfg, req), respPayload),
		}, nil
	}

	var fx *adapter.FXInfo
	payCcy := normalizeCurrency(req.PayCurrency)
	if payCcy != "" && payCcy != ccy {
		rate := lookupFXRate(ccy, payCcy)
		fx = &adapter.FXInfo{
			OriginalCurrency: payCcy,
			OriginalAmount:   req.Amount.Mul(rate).Round(2),
			ExchangeRate:     rate,
		}
	}

	checkout := buildSandboxCheckout(req.OrderNo, method, req.IntegrationMode, now, req.ExpireSeconds)
	rec := &sandboxPayin{
		OrderNo:        req.OrderNo,
		ChannelOrderNo: chOrderNo,
		MethodCode:     method,
		Currency:       ccy,
		Amount:         req.Amount,
		FeeAmount:      req.Amount.Mul(decimal.RequireFromString("0.015")).Round(2),
		Status:         adapter.StatusPending,
		Preauth:        req.Preauth,
		FX:             fx,
		Checkout:       checkout,
		CreatedAt:      now,
	}
	if req.Card != nil && req.Card.Number != "" {
		rec.CardMasked = mask.CardPAN(req.Card.Number)
	} else if method == "CARD" {
		rec.CardMasked = "411111******1111"
	}

	switch scenario {
	case ScenarioSuccess:
		rec.Status = adapter.StatusSuccess
		rec.ActualAmount = req.Amount
		paid := now
		rec.PaidAt = &paid
		if method == "CARD" {
			is3ds := false
			rec.Is3DS = &is3ds
			rec.PaymentToken = "sbx_tok_" + req.OrderNo
		}
	case ScenarioRequires3DS:
		rec.Status = adapter.StatusRequiresAction
		is3ds := true
		rec.Is3DS = &is3ds
		rec.Checkout = &adapter.CheckoutAction{
			Type:        adapter.Action3DSChallenge,
			RedirectURL: "https://sandbox.tradego.local/3ds/challenge/" + req.OrderNo,
			ClientToken: "sbx_client_tok_" + req.OrderNo,
			ThreeDSParams: map[string]any{
				"acs_url":     "https://sandbox.tradego.local/3ds/acs/" + req.OrderNo,
				"creq":        base64.StdEncoding.EncodeToString([]byte("3ds_challenge_" + req.OrderNo)),
				"three_ds_v2": true,
			},
			ExpiresAt: checkout.ExpiresAt,
		}
	case ScenarioPartialSuccess:
		rec.Status = adapter.StatusPartialSuccess
		rec.ActualAmount = req.Amount.Mul(decimal.RequireFromString("0.60")).Round(2)
		paid := now
		rec.PaidAt = &paid
	case ScenarioOverpaid:
		rec.Status = adapter.StatusOverpaid
		rec.ActualAmount = req.Amount.Mul(decimal.RequireFromString("1.10")).Round(2)
		paid := now
		rec.PaidAt = &paid
	case ScenarioFinalFail:
		rec.Status = adapter.StatusFinalFail
		rec.Err = &adapter.NormalizedError{
			StdCode:       "ISSUER_DECLINED",
			Category:      adapter.ErrCategoryUser,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       "SBX_DECLINED_05",
			RawMessage:    "sandbox simulated issuer decline (do not honor)",
		}
	default:
		rec.Status = adapter.StatusPending
	}

	a.mu.Lock()
	a.initBalancesLocked(cfg)
	a.payins[rec.OrderNo] = rec
	a.payinByChannelNo[rec.ChannelOrderNo] = rec.OrderNo
	// 即时入账类终态（非预授权）记入沙盒待结算余额，方便余额对账测试
	if !rec.Preauth && (rec.Status == adapter.StatusSuccess || rec.Status == adapter.StatusPartialSuccess || rec.Status == adapter.StatusOverpaid) {
		bal := a.getOrCreateBalanceLocked(ccy)
		netAmt := rec.ActualAmount.Sub(rec.FeeAmount)
		if netAmt.IsPositive() {
			bal.Unsettled = bal.Unsettled.Add(netAmt)
		}
	}
	a.mu.Unlock()

	respPayload := map[string]any{
		"channel_order_no": rec.ChannelOrderNo,
		"status":           string(rec.Status),
		"amount":           rec.Amount.String(),
		"actual_amount":    rec.ActualAmount.String(),
		"currency":         rec.Currency,
		"webhook_secret":   cfg.WebhookSecret, // 故意放进原始响应，验证审计脱敏必抹除
	}
	meta := buildTransportMeta("/sandbox/v1/payin/create", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
		buildPayinReqAudit(cfg, req), respPayload)
	return payinToResponse(rec, meta), nil
}

// QueryPayin 从沙盒内存状态机查询代收订单当前状态。
func (a *Adapter) QueryPayin(ctx context.Context, cred adapter.AccountCredentials, req adapter.QueryPayinRequest) (*adapter.PayinResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if err := simulateDelay(ctx, cfg.SimulatedDelayMs); err != nil {
		return nil, err
	}

	a.mu.RLock()
	rec := a.findPayinLocked(req.OrderNo, req.ChannelOrderNo)
	a.mu.RUnlock()
	if rec == nil {
		return nil, fmt.Errorf("%w: payin order_no=%q channel_order_no=%q", adapter.ErrOrderNotFound, req.OrderNo, req.ChannelOrderNo)
	}

	meta := buildTransportMeta("/sandbox/v1/payin/query", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
		map[string]any{"order_no": req.OrderNo, "channel_order_no": req.ChannelOrderNo},
		map[string]any{"channel_order_no": rec.ChannelOrderNo, "status": string(rec.Status), "actual_amount": rec.ActualAmount.String()})
	return payinToResponse(rec, meta), nil
}

// CapturePayin 对沙盒预授权代收订单执行全额或部分请款，并将实收资金计入待结算余额。
func (a *Adapter) CapturePayin(ctx context.Context, cred adapter.AccountCredentials, req adapter.CaptureRequest) (*adapter.PayinResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if err := simulateDelay(ctx, cfg.SimulatedDelayMs); err != nil {
		return nil, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	a.initBalancesLocked(cfg)
	rec := a.findPayinLocked(req.OrderNo, req.ChannelOrderNo)
	if rec == nil {
		return nil, fmt.Errorf("%w: preauth order %q not found", adapter.ErrOrderNotFound, req.OrderNo)
	}
	if !rec.Preauth {
		return nil, fmt.Errorf("%w: order %q is not a preauth transaction", adapter.ErrInvalidRequest, rec.OrderNo)
	}
	if rec.Voided {
		return nil, fmt.Errorf("%w: order %q already voided", adapter.ErrInvalidRequest, rec.OrderNo)
	}

	captureAmt := req.Amount
	if captureAmt.LessThanOrEqual(decimal.Zero) {
		captureAmt = rec.Amount
	}
	if captureAmt.GreaterThan(rec.Amount) {
		return nil, fmt.Errorf("%w: capture amount %s exceeds authorized amount %s", adapter.ErrInvalidRequest, captureAmt, rec.Amount)
	}

	if !rec.Captured {
		now := a.nowFunc()
		rec.Captured = true
		rec.Status = adapter.StatusSuccess
		rec.ActualAmount = captureAmt
		rec.PaidAt = &now
		bal := a.getOrCreateBalanceLocked(rec.Currency)
		bal.Unsettled = bal.Unsettled.Add(captureAmt)
	}

	meta := buildTransportMeta("/sandbox/v1/payin/capture", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
		map[string]any{"order_no": rec.OrderNo, "capture_no": req.CaptureNo, "amount": captureAmt.String()},
		map[string]any{"channel_order_no": rec.ChannelOrderNo, "status": string(rec.Status), "captured_amount": rec.ActualAmount.String()})
	return payinToResponse(rec, meta), nil
}

// VoidPayin 对未请款的沙盒预授权代收订单执行撤销解冻。
func (a *Adapter) VoidPayin(ctx context.Context, cred adapter.AccountCredentials, req adapter.VoidRequest) (*adapter.PayinResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if err := simulateDelay(ctx, cfg.SimulatedDelayMs); err != nil {
		return nil, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	rec := a.findPayinLocked(req.OrderNo, req.ChannelOrderNo)
	if rec == nil {
		return nil, fmt.Errorf("%w: preauth order %q not found", adapter.ErrOrderNotFound, req.OrderNo)
	}
	if !rec.Preauth {
		return nil, fmt.Errorf("%w: order %q is not a preauth transaction", adapter.ErrInvalidRequest, rec.OrderNo)
	}
	if rec.Captured {
		return nil, fmt.Errorf("%w: order %q already captured and cannot be voided", adapter.ErrInvalidRequest, rec.OrderNo)
	}

	rec.Voided = true
	rec.Status = adapter.StatusFinalFail
	rec.Err = &adapter.NormalizedError{
		StdCode:     "PREAUTH_VOIDED",
		Category:    adapter.ErrCategoryUser,
		IsFinalFail: true,
		RawCode:     "SBX_VOIDED",
		RawMessage:  firstNonEmpty(req.Reason, "preauth voided by merchant"),
	}

	meta := buildTransportMeta("/sandbox/v1/payin/void", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
		map[string]any{"order_no": rec.OrderNo, "reason": req.Reason},
		map[string]any{"channel_order_no": rec.ChannelOrderNo, "status": string(rec.Status)})
	return payinToResponse(rec, meta), nil
}

// CreateRefund 在沙盒中发起全额或部分退款，校验累计退款额不可超过原实收金额。
func (a *Adapter) CreateRefund(ctx context.Context, cred adapter.AccountCredentials, req adapter.RefundRequest) (*adapter.RefundResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.RefundNo) == "" || req.Amount.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: refund_no and positive amount required", adapter.ErrInvalidRequest)
	}
	if err := simulateDelay(ctx, cfg.SimulatedDelayMs); err != nil {
		return nil, err
	}

	explicitScenario := ""
	if req.Extra != nil {
		if raw, ok := req.Extra[ExtraScenarioKey].(string); ok {
			explicitScenario = strings.ToUpper(strings.TrimSpace(raw))
		}
	}
	if explicitScenario == ScenarioTimeoutUnknown {
		normErr := timeoutNormalizedError("simulated upstream timeout on refund create")
		return &adapter.RefundResponse{
			ChannelRefundNo: "SBX_RF_" + req.RefundNo,
			Status:          adapter.StatusUnknown,
			RefundAmount:    req.Amount,
			Currency:        normalizeCurrency(req.Currency),
			Error:           normErr,
			Transport: buildTransportMeta("/sandbox/v1/refund/create", cfg.APIKey, http.StatusGatewayTimeout, 1500,
				map[string]any{"refund_no": req.RefundNo, "order_no": req.OrderNo, "amount": req.Amount.String()},
				map[string]any{"status": string(adapter.StatusUnknown)}),
		}, nil
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	// 幂等重入：相同 RefundNo 直接返回既有结果
	if existing, ok := a.refunds[req.RefundNo]; ok {
		meta := buildTransportMeta("/sandbox/v1/refund/create", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
			map[string]any{"refund_no": req.RefundNo},
			map[string]any{"channel_refund_no": existing.ChannelRefundNo, "status": string(existing.Status)})
		return refundToResponse(existing, meta), nil
	}

	orig := a.findPayinLocked(req.OrderNo, req.ChannelOrderNo)
	if orig != nil {
		refundable := orig.ActualAmount
		if refundable.LessThanOrEqual(decimal.Zero) {
			refundable = orig.Amount
		}
		if orig.RefundedTotal.Add(req.Amount).GreaterThan(refundable) {
			return nil, fmt.Errorf("%w: refund amount %s exceeds remaining refundable %s",
				adapter.ErrInvalidRequest, req.Amount, refundable.Sub(orig.RefundedTotal))
		}
	}

	now := a.nowFunc()
	ccy := normalizeCurrency(req.Currency)
	if ccy == "" && orig != nil {
		ccy = orig.Currency
	}
	ref := &sandboxRefund{
		RefundNo:         req.RefundNo,
		ChannelRefundNo:  "SBX_RF_" + req.RefundNo,
		OrderNo:          req.OrderNo,
		ChannelOrderNo:   req.ChannelOrderNo,
		Currency:         ccy,
		Amount:           req.Amount,
		FeeAmount:        decimal.Zero,
		Status:           adapter.StatusSuccess,
		PaymentReference: "UTRRF" + strings.ToUpper(req.RefundNo),
		RefundedAt:       &now,
	}
	if explicitScenario == ScenarioPending {
		ref.Status = adapter.StatusPending
		ref.RefundedAt = nil
	} else if explicitScenario == ScenarioFinalFail {
		ref.Status = adapter.StatusFinalFail
		ref.RefundedAt = nil
		ref.Err = &adapter.NormalizedError{
			StdCode:     "REFUND_REJECTED",
			Category:    adapter.ErrCategoryChannel,
			IsFinalFail: true,
			RawCode:     "SBX_RF_FAIL",
			RawMessage:  "sandbox simulated refund failure",
		}
	}

	if orig != nil && ref.Status != adapter.StatusFinalFail {
		orig.RefundedTotal = orig.RefundedTotal.Add(req.Amount)
	}
	a.refunds[ref.RefundNo] = ref
	a.refundByChNo[ref.ChannelRefundNo] = ref.RefundNo

	meta := buildTransportMeta("/sandbox/v1/refund/create", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
		map[string]any{"refund_no": req.RefundNo, "order_no": req.OrderNo, "amount": req.Amount.String()},
		map[string]any{"channel_refund_no": ref.ChannelRefundNo, "status": string(ref.Status), "payment_reference": ref.PaymentReference})
	return refundToResponse(ref, meta), nil
}

// QueryRefund 查询沙盒退款单的当前状态。
func (a *Adapter) QueryRefund(ctx context.Context, cred adapter.AccountCredentials, req adapter.QueryRefundRequest) (*adapter.RefundResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if err := simulateDelay(ctx, cfg.SimulatedDelayMs); err != nil {
		return nil, err
	}

	a.mu.RLock()
	ref := a.findRefundLocked(req.RefundNo, req.ChannelRefundNo)
	a.mu.RUnlock()
	if ref == nil {
		return nil, fmt.Errorf("%w: refund_no=%q channel_refund_no=%q", adapter.ErrOrderNotFound, req.RefundNo, req.ChannelRefundNo)
	}

	meta := buildTransportMeta("/sandbox/v1/refund/query", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
		map[string]any{"refund_no": req.RefundNo, "channel_refund_no": req.ChannelRefundNo},
		map[string]any{"channel_refund_no": ref.ChannelRefundNo, "status": string(ref.Status)})
	return refundToResponse(ref, meta), nil
}

// CreatePayout 模拟发起上游代付出款，实时校验并冻结/扣减沙盒币种余额，覆盖部分成功与超时 UNKNOWN 铁律。
func (a *Adapter) CreatePayout(ctx context.Context, cred adapter.AccountCredentials, req adapter.PayoutRequest) (*adapter.PayoutResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.OrderNo) == "" || req.Amount.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: payout order_no and positive amount required", adapter.ErrInvalidRequest)
	}
	if err := simulateDelay(ctx, cfg.SimulatedDelayMs); err != nil {
		return &adapter.PayoutResponse{
			Status:   adapter.StatusUnknown,
			Amount:   req.Amount,
			Currency: normalizeCurrency(req.Currency),
			Error:    timeoutNormalizedError("context canceled during payout"),
			Transport: buildTransportMeta("/sandbox/v1/payout/create", cfg.APIKey, 0, cfg.SimulatedDelayMs,
				map[string]any{"order_no": req.OrderNo}, map[string]any{"error": err.Error()}),
		}, nil
	}

	now := a.nowFunc()
	ccy := normalizeCurrency(req.Currency)
	scenario := ResolveScenario(req.Extra, req.Amount, cfg.MagicAmountEnabled())
	chOrderNo := "SBX_PO_" + req.OrderNo
	bankRef := "UTRPO" + strings.ToUpper(req.OrderNo)

	a.mu.Lock()
	defer a.mu.Unlock()
	a.initBalancesLocked(cfg)

	// 超时场景：冻结资金后直接返回 UNKNOWN（绝不判失败、绝不退回余额）
	if scenario == ScenarioTimeoutUnknown {
		bal := a.getOrCreateBalanceLocked(ccy)
		if bal.Available.GreaterThanOrEqual(req.Amount) {
			bal.Available = bal.Available.Sub(req.Amount)
			bal.Frozen = bal.Frozen.Add(req.Amount)
		}
		normErr := timeoutNormalizedError("simulated upstream timeout on payout create")
		rec := &sandboxPayout{
			OrderNo:         req.OrderNo,
			ChannelOrderNo:  chOrderNo,
			MethodCode:      strings.ToUpper(strings.TrimSpace(req.MethodCode)),
			Currency:        ccy,
			Amount:          req.Amount,
			FeeAmount:       decimal.NewFromInt(1),
			Status:          adapter.StatusUnknown,
			BankReferenceNo: bankRef,
			Beneficiary:     req.Beneficiary,
			Purpose:         req.Purpose,
			CreatedAt:       now,
			Err:             normErr,
		}
		a.payouts[rec.OrderNo] = rec
		a.payoutByChNo[rec.ChannelOrderNo] = rec.OrderNo
		meta := buildTransportMeta("/sandbox/v1/payout/create", cfg.APIKey, http.StatusGatewayTimeout, maxInt64(cfg.SimulatedDelayMs, 1500),
			buildPayoutReqAudit(cfg, req), map[string]any{"status": string(adapter.StatusUnknown), "code": normErr.RawCode})
		return payoutToResponse(rec, meta), nil
	}

	bal := a.getOrCreateBalanceLocked(ccy)
	// 余额不足直接返回明确终态失败（上游拒单，未动账）
	if scenario != ScenarioFinalFail && bal.Available.LessThan(req.Amount) {
		normErr := &adapter.NormalizedError{
			StdCode:       "INSUFFICIENT_CHANNEL_BALANCE",
			Category:      adapter.ErrCategoryChannel,
			IsFinalFail:   true,
			AllowFailover: true,
			RawCode:       "SBX_BAL_LOW",
			RawMessage:    fmt.Sprintf("insufficient sandbox channel balance: available=%s required=%s", bal.Available, req.Amount),
		}
		rec := &sandboxPayout{
			OrderNo:        req.OrderNo,
			ChannelOrderNo: chOrderNo,
			MethodCode:     strings.ToUpper(strings.TrimSpace(req.MethodCode)),
			Currency:       ccy,
			Amount:         req.Amount,
			FailedAmount:   req.Amount,
			Status:         adapter.StatusFinalFail,
			Beneficiary:    req.Beneficiary,
			Purpose:        req.Purpose,
			CreatedAt:      now,
			Err:            normErr,
		}
		a.payouts[rec.OrderNo] = rec
		a.payoutByChNo[rec.ChannelOrderNo] = rec.OrderNo
		meta := buildTransportMeta("/sandbox/v1/payout/create", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
			buildPayoutReqAudit(cfg, req), map[string]any{"status": string(rec.Status), "code": normErr.RawCode})
		return payoutToResponse(rec, meta), nil
	}

	rec := &sandboxPayout{
		OrderNo:         req.OrderNo,
		ChannelOrderNo:  chOrderNo,
		MethodCode:      strings.ToUpper(strings.TrimSpace(req.MethodCode)),
		Currency:        ccy,
		Amount:          req.Amount,
		FeeAmount:       decimal.NewFromInt(1),
		Status:          adapter.StatusPending,
		BankReferenceNo: bankRef,
		Beneficiary:     req.Beneficiary,
		Purpose:         req.Purpose,
		CreatedAt:       now,
	}

	switch scenario {
	case ScenarioSuccess:
		bal.Available = bal.Available.Sub(req.Amount)
		rec.Status = adapter.StatusSuccess
		rec.SuccessAmount = req.Amount
		rec.FailedAmount = decimal.Zero
		paid := now
		rec.PaidAt = &paid
	case ScenarioPartialSuccess:
		// 严格守恒：SuccessAmount + FailedAmount == Amount
		successAmt := req.Amount.Mul(decimal.RequireFromString("0.60")).Round(2)
		failedAmt := req.Amount.Sub(successAmt)
		bal.Available = bal.Available.Sub(successAmt)
		rec.Status = adapter.StatusPartialSuccess
		rec.SuccessAmount = successAmt
		rec.FailedAmount = failedAmt
		paid := now
		rec.PaidAt = &paid
	case ScenarioFinalFail:
		rec.Status = adapter.StatusFinalFail
		rec.SuccessAmount = decimal.Zero
		rec.FailedAmount = req.Amount
		rec.Err = &adapter.NormalizedError{
			StdCode:       "INVALID_BENEFICIARY_ACCOUNT",
			Category:      adapter.ErrCategoryUser,
			IsFinalFail:   true,
			AllowFailover: false,
			RawCode:       "SBX_ACCT_INVALID",
			RawMessage:    "sandbox simulated beneficiary account rejected",
		}
	default:
		// PENDING 场景先将资金从 Available 转入 Frozen，待回调或取消时释放/实扣
		bal.Available = bal.Available.Sub(req.Amount)
		bal.Frozen = bal.Frozen.Add(req.Amount)
		rec.Status = adapter.StatusPending
		rec.Cancelable = true
		if rec.MethodCode == "H5_CLAIM" || rec.MethodCode == "APPLE_CASH" {
			rec.ClaimToken = "sbx_claim_" + req.OrderNo
			rec.ClaimURL = "https://sandbox.tradego.local/payout/claim/" + rec.ClaimToken
			rec.Unclaimed = true
		}
	}

	a.payouts[rec.OrderNo] = rec
	a.payoutByChNo[rec.ChannelOrderNo] = rec.OrderNo

	meta := buildTransportMeta("/sandbox/v1/payout/create", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
		buildPayoutReqAudit(cfg, req),
		map[string]any{
			"channel_order_no":  rec.ChannelOrderNo,
			"status":            string(rec.Status),
			"success_amount":    rec.SuccessAmount.String(),
			"failed_amount":     rec.FailedAmount.String(),
			"bank_reference_no": rec.BankReferenceNo,
		})
	return payoutToResponse(rec, meta), nil
}

// QueryPayout 从沙盒内存状态机查询代付订单当前状态。
func (a *Adapter) QueryPayout(ctx context.Context, cred adapter.AccountCredentials, req adapter.QueryPayoutRequest) (*adapter.PayoutResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if err := simulateDelay(ctx, cfg.SimulatedDelayMs); err != nil {
		return nil, err
	}

	a.mu.RLock()
	rec := a.findPayoutLocked(req.OrderNo, req.ChannelOrderNo)
	a.mu.RUnlock()
	if rec == nil {
		return nil, fmt.Errorf("%w: payout order_no=%q channel_order_no=%q", adapter.ErrOrderNotFound, req.OrderNo, req.ChannelOrderNo)
	}

	meta := buildTransportMeta("/sandbox/v1/payout/query", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
		map[string]any{"order_no": req.OrderNo, "channel_order_no": req.ChannelOrderNo},
		map[string]any{"channel_order_no": rec.ChannelOrderNo, "status": string(rec.Status), "bank_reference_no": rec.BankReferenceNo})
	return payoutToResponse(rec, meta), nil
}

// CancelPayout 模拟取消尚未出款的沙盒代付订单。
// 资金安全铁律：仅 PENDING 状态允许撤销并回补可用余额（Cancelled=true, FINAL_FAIL）；
// 已成功订单拒绝取消；超时场景强制返回 Cancelled=false 且 Status=UNKNOWN。
func (a *Adapter) CancelPayout(ctx context.Context, cred adapter.AccountCredentials, req adapter.CancelPayoutRequest) (*adapter.CancelPayoutResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if err := simulateDelay(ctx, cfg.SimulatedDelayMs); err != nil {
		return &adapter.CancelPayoutResponse{
			ChannelOrderNo: req.ChannelOrderNo,
			Status:         adapter.StatusUnknown,
			Cancelled:      false,
			Error:          timeoutNormalizedError("context canceled during payout cancel"),
			Transport: buildTransportMeta("/sandbox/v1/payout/cancel", cfg.APIKey, 0, cfg.SimulatedDelayMs,
				map[string]any{"order_no": req.OrderNo}, map[string]any{"error": err.Error()}),
		}, nil
	}

	scenario := ResolveScenario(req.Extra, decimal.Zero, false)
	if scenario == ScenarioTimeoutUnknown {
		normErr := timeoutNormalizedError("simulated upstream timeout on payout cancel")
		return &adapter.CancelPayoutResponse{
			ChannelOrderNo: req.ChannelOrderNo,
			Status:         adapter.StatusUnknown,
			Cancelled:      false,
			Error:          normErr,
			Transport: buildTransportMeta("/sandbox/v1/payout/cancel", cfg.APIKey, http.StatusGatewayTimeout, 1500,
				map[string]any{"order_no": req.OrderNo, "reason": req.Reason},
				map[string]any{"cancelled": false, "status": string(adapter.StatusUnknown)}),
		}, nil
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	rec := a.findPayoutLocked(req.OrderNo, req.ChannelOrderNo)
	if rec == nil {
		return nil, fmt.Errorf("%w: payout order_no=%q channel_order_no=%q", adapter.ErrOrderNotFound, req.OrderNo, req.ChannelOrderNo)
	}

	switch rec.Status {
	case adapter.StatusPending:
		// 撤销成功：将冻结金额退回沙盒可用余额并置为明确终态失败
		bal := a.getOrCreateBalanceLocked(rec.Currency)
		if bal.Frozen.GreaterThanOrEqual(rec.Amount) {
			bal.Frozen = bal.Frozen.Sub(rec.Amount)
			bal.Available = bal.Available.Add(rec.Amount)
		}
		rec.Status = adapter.StatusFinalFail
		rec.SuccessAmount = decimal.Zero
		rec.FailedAmount = rec.Amount
		rec.Unclaimed = false
		rec.Cancelable = false
		rec.Err = &adapter.NormalizedError{
			StdCode:     "PAYOUT_CANCELLED",
			Category:    adapter.ErrCategoryUser,
			IsFinalFail: true,
			RawCode:     "SBX_PO_CANCELLED",
			RawMessage:  firstNonEmpty(req.Reason, "cancelled before bank disbursement"),
		}
		meta := buildTransportMeta("/sandbox/v1/payout/cancel", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
			map[string]any{"order_no": rec.OrderNo, "reason": req.Reason},
			map[string]any{"channel_order_no": rec.ChannelOrderNo, "cancelled": true, "status": string(rec.Status)})
		return &adapter.CancelPayoutResponse{
			ChannelOrderNo: rec.ChannelOrderNo,
			Status:         rec.Status,
			Cancelled:      true,
			Error:          rec.Err,
			Transport:      meta,
		}, nil

	case adapter.StatusFinalFail:
		// 幂等重入：已取消/已失败订单保持 Cancelled=true + FINAL_FAIL
		meta := buildTransportMeta("/sandbox/v1/payout/cancel", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
			map[string]any{"order_no": rec.OrderNo},
			map[string]any{"channel_order_no": rec.ChannelOrderNo, "cancelled": true, "status": string(rec.Status)})
		return &adapter.CancelPayoutResponse{
			ChannelOrderNo: rec.ChannelOrderNo,
			Status:         adapter.StatusFinalFail,
			Cancelled:      true,
			Error:          rec.Err,
			Transport:      meta,
		}, nil

	case adapter.StatusSuccess, adapter.StatusPartialSuccess:
		// 已出款终态严禁取消
		normErr := &adapter.NormalizedError{
			StdCode:     "PAYOUT_CANNOT_CANCEL",
			Category:    adapter.ErrCategoryParam,
			IsFinalFail: false,
			RawCode:     "SBX_PO_ALREADY_PAID",
			RawMessage:  "payout already disbursed and cannot be cancelled",
		}
		meta := buildTransportMeta("/sandbox/v1/payout/cancel", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
			map[string]any{"order_no": rec.OrderNo},
			map[string]any{"channel_order_no": rec.ChannelOrderNo, "cancelled": false, "status": string(rec.Status)})
		return &adapter.CancelPayoutResponse{
			ChannelOrderNo: rec.ChannelOrderNo,
			Status:         rec.Status,
			Cancelled:      false,
			Error:          normErr,
			Transport:      meta,
		}, nil

	default:
		// 订单本身处于 UNKNOWN 时无法确认取消结果
		normErr := timeoutNormalizedError("payout state unknown, cancellation unconfirmed")
		meta := buildTransportMeta("/sandbox/v1/payout/cancel", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
			map[string]any{"order_no": rec.OrderNo},
			map[string]any{"channel_order_no": rec.ChannelOrderNo, "cancelled": false, "status": string(adapter.StatusUnknown)})
		return &adapter.CancelPayoutResponse{
			ChannelOrderNo: rec.ChannelOrderNo,
			Status:         adapter.StatusUnknown,
			Cancelled:      false,
			Error:          normErr,
			Transport:      meta,
		}, nil
	}
}

// GetPayoutReceipt 获取沙盒代付电子回执单，按 Format 支持返回 URL、真实 PNG 图像 Base64、PDF Base64、HTML 或结构化字段。
// 无论返回哪种形态，StructuredData 均完整附带，且 Transport.MaskedResponse 自动截断大体积 Base64 防止日志膨胀。
func (a *Adapter) GetPayoutReceipt(ctx context.Context, cred adapter.AccountCredentials, req adapter.PayoutReceiptRequest) (*adapter.PayoutReceiptResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if err := simulateDelay(ctx, cfg.SimulatedDelayMs); err != nil {
		return nil, err
	}

	a.mu.RLock()
	rec := a.findPayoutLocked(req.OrderNo, req.ChannelOrderNo)
	a.mu.RUnlock()
	if rec == nil {
		return nil, fmt.Errorf("%w: payout order_no=%q channel_order_no=%q", adapter.ErrOrderNotFound, req.OrderNo, req.ChannelOrderNo)
	}
	if rec.Status != adapter.StatusSuccess && rec.Status != adapter.StatusPartialSuccess {
		return &adapter.PayoutReceiptResponse{
			ChannelOrderNo:  rec.ChannelOrderNo,
			BankReferenceNo: rec.BankReferenceNo,
			Error: &adapter.NormalizedError{
				StdCode:     "RECEIPT_NOT_READY",
				Category:    adapter.ErrCategoryParam,
				IsFinalFail: false,
				RawCode:     "SBX_RECEIPT_PENDING",
				RawMessage:  fmt.Sprintf("payout status is %s, receipt available only after disbursement", rec.Status),
			},
			Transport: buildTransportMeta("/sandbox/v1/payout/receipt", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
				map[string]any{"order_no": rec.OrderNo, "format": req.Format},
				map[string]any{"code": "SBX_RECEIPT_PENDING", "status": string(rec.Status)}),
		}, nil
	}

	now := a.nowFunc()
	issuedAt := now
	if rec.PaidAt != nil {
		issuedAt = *rec.PaidAt
	}
	displayAmt := rec.Amount
	if req.UseActualAmount && rec.SuccessAmount.IsPositive() {
		displayAmt = rec.SuccessAmount
	}

	structured := map[string]any{
		"order_no":          rec.OrderNo,
		"channel_order_no":  rec.ChannelOrderNo,
		"bank_reference_no": rec.BankReferenceNo,
		"currency":          rec.Currency,
		"amount":            displayAmt.StringFixed(2),
		"beneficiary_name":  rec.Beneficiary.AccountName,
		"beneficiary_acct":  mask.CardPAN(rec.Beneficiary.AccountNo),
		"bank_code":         rec.Beneficiary.BankCode,
		"status":            string(rec.Status),
		"issued_at":         issuedAt.Format(time.RFC3339),
	}
	if req.ShowFee {
		structured["fee_amount"] = rec.FeeAmount.StringFixed(2)
	}
	if req.ShowRemark && rec.Purpose != "" {
		structured["remark"] = rec.Purpose
	}

	format := strings.ToUpper(strings.TrimSpace(req.Format))
	if format == "" {
		format = string(adapter.ReceiptTypeBase64)
	}

	out := &adapter.PayoutReceiptResponse{
		ChannelOrderNo:  rec.ChannelOrderNo,
		BankReferenceNo: rec.BankReferenceNo,
		StructuredData:  structured,
		IssuedAt:        &issuedAt,
	}

	rawRespForLog := map[string]any{
		"channel_order_no":  rec.ChannelOrderNo,
		"bank_reference_no": rec.BankReferenceNo,
	}

	switch format {
	case string(adapter.ReceiptTypeURL):
		exp := now.Add(1 * time.Hour)
		out.ReceiptType = adapter.ReceiptTypeURL
		out.ContentType = "application/pdf"
		out.FileName = fmt.Sprintf("receipt_%s.pdf", rec.OrderNo)
		out.ReceiptURL = fmt.Sprintf("https://sandbox.tradego.local/receipts/%s.pdf?exp=%d&sig=sbx_signed", rec.ChannelOrderNo, exp.Unix())
		out.URLExpiresAt = &exp
		rawRespForLog["receipt_type"] = string(out.ReceiptType)
		rawRespForLog["receipt_url"] = out.ReceiptURL

	case "PDF":
		pdfBytes := buildMinimalReceiptPDF(rec, displayAmt, issuedAt)
		b64 := base64.StdEncoding.EncodeToString(pdfBytes)
		out.ReceiptType = adapter.ReceiptTypeBase64
		out.ContentType = "application/pdf"
		out.FileName = fmt.Sprintf("receipt_%s.pdf", rec.OrderNo)
		out.ContentBase64 = b64
		rawRespForLog["receipt_type"] = string(out.ReceiptType)
		rawRespForLog["content_type"] = out.ContentType
		rawRespForLog["content_base64"] = b64

	case string(adapter.ReceiptTypeHTML):
		out.ReceiptType = adapter.ReceiptTypeHTML
		out.ContentType = "text/html; charset=utf-8"
		out.FileName = fmt.Sprintf("receipt_%s.html", rec.OrderNo)
		out.HTMLContent = fmt.Sprintf(
			"<!doctype html><html><body><h2>Payout Receipt</h2><p>Order: %s</p><p>UTR: %s</p><p>Amount: %s %s</p></body></html>",
			rec.OrderNo, rec.BankReferenceNo, displayAmt.StringFixed(2), rec.Currency,
		)
		rawRespForLog["receipt_type"] = string(out.ReceiptType)

	case string(adapter.ReceiptTypeStructured):
		out.ReceiptType = adapter.ReceiptTypeStructured
		out.ContentType = "application/json"
		out.FileName = fmt.Sprintf("receipt_%s.json", rec.OrderNo)
		rawRespForLog["receipt_type"] = string(out.ReceiptType)
		rawRespForLog["structured"] = structured

	default: // BASE64 / IMAGE：生成合法 PNG 图像字节并编码为 Base64
		pngBytes, pErr := buildReceiptPNG()
		if pErr != nil {
			return nil, fmt.Errorf("sandbox_psp: generate receipt png: %w", pErr)
		}
		b64 := base64.StdEncoding.EncodeToString(pngBytes)
		out.ReceiptType = adapter.ReceiptTypeBase64
		out.ContentType = "image/png"
		out.FileName = fmt.Sprintf("receipt_%s.png", rec.OrderNo)
		out.ContentBase64 = b64
		rawRespForLog["receipt_type"] = string(out.ReceiptType)
		rawRespForLog["content_type"] = out.ContentType
		rawRespForLog["content_base64"] = b64
	}

	out.Transport = buildTransportMeta("/sandbox/v1/payout/receipt", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
		map[string]any{"order_no": rec.OrderNo, "format": format, "lang": req.Lang},
		rawRespForLog)
	return out, nil
}

// BuildSignedCallback 构造带真实 HMAC-SHA256 签名与防重放时间戳请求头的沙盒 Webhook 回调请求，
// 便于单元测试与本地联调精准模拟上游异步通知。
func BuildSignedCallback(secret string, payload map[string]any, ts time.Time) (http.Header, []byte, error) {
	if strings.TrimSpace(secret) == "" {
		secret = defaultWebhookSecret
	}
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, fmt.Errorf("sandbox_psp: marshal callback payload: %w", err)
	}
	tsStr := strconv.FormatInt(ts.Unix(), 10)
	sig := computeHMACSHA256(secret, tsStr, rawBody)

	headers := make(http.Header)
	headers.Set("Content-Type", "application/json; charset=utf-8")
	headers.Set(HeaderTimestamp, tsStr)
	headers.Set(HeaderSignature, sig)
	return headers, rawBody, nil
}

// ParseCallback 依次执行来源 IP CIDR 白名单校验 -> 时间戳防重放校验 -> HMAC-SHA256 常量时间验签，
// 并以通用 Map 方式解码（不因上游新增扩展字段而破坏验签或解析），输出标准 CallbackResult。
func (a *Adapter) ParseCallback(_ context.Context, cred adapter.AccountCredentials, req adapter.CallbackRequest) (*adapter.CallbackResult, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	maskedPayload := adapter.MaskJSONBytes(req.RawBody)

	// 1. 来源 IP CIDR 白名单校验
	if !adapter.VerifyWebhookIP(req.SourceIP, cred.WebhookIPWhitelist) {
		return &adapter.CallbackResult{
			VerifyStatus:     adapter.VerifyIPRejected,
			AckHTTPStatus:    http.StatusForbidden,
			AckBody:          "FORBIDDEN",
			AckContentType:   "text/plain; charset=utf-8",
			MaskedRawPayload: maskedPayload,
		}, fmt.Errorf("%w: ip=%q", adapter.ErrWebhookIPDenied, req.SourceIP)
	}

	// 2. 时间戳防重放窗口校验
	tsHeader := strings.TrimSpace(req.Headers.Get(HeaderTimestamp))
	tsSec, parseErr := strconv.ParseInt(tsHeader, 10, 64)
	if tsHeader == "" || parseErr != nil {
		return &adapter.CallbackResult{
			VerifyStatus:     adapter.VerifyReplayRejected,
			AckHTTPStatus:    http.StatusBadRequest,
			AckBody:          "INVALID_TIMESTAMP",
			AckContentType:   "text/plain; charset=utf-8",
			MaskedRawPayload: maskedPayload,
		}, fmt.Errorf("%w: missing or malformed %s", adapter.ErrWebhookReplay, HeaderTimestamp)
	}
	skew := a.nowFunc().Unix() - tsSec
	if skew < 0 {
		skew = -skew
	}
	if skew > cfg.ClockSkewSeconds {
		return &adapter.CallbackResult{
			VerifyStatus:     adapter.VerifyReplayRejected,
			AckHTTPStatus:    http.StatusBadRequest,
			AckBody:          "TIMESTAMP_EXPIRED",
			AckContentType:   "text/plain; charset=utf-8",
			MaskedRawPayload: maskedPayload,
		}, fmt.Errorf("%w: skew=%ds exceeds limit=%ds", adapter.ErrWebhookReplay, skew, cfg.ClockSkewSeconds)
	}

	// 3. HMAC-SHA256 常量时间验签（基于原始请求体字节）
	gotSig := strings.ToLower(strings.TrimSpace(req.Headers.Get(HeaderSignature)))
	wantSig := computeHMACSHA256(cfg.WebhookSecret, tsHeader, req.RawBody)
	if gotSig == "" || !hmac.Equal([]byte(gotSig), []byte(wantSig)) {
		return &adapter.CallbackResult{
			VerifyStatus:     adapter.VerifySignFailed,
			AckHTTPStatus:    http.StatusUnauthorized,
			AckBody:          "INVALID_SIGNATURE",
			AckContentType:   "text/plain; charset=utf-8",
			MaskedRawPayload: maskedPayload,
		}, fmt.Errorf("%w: hmac mismatch", adapter.ErrWebhookSignInvalid)
	}

	// 4. 通用 Map 解码（兼容上游新增未知字段，同时使用 json.Number 保护大数与精度）
	payload, decErr := adapter.DecodeJSONMap(req.RawBody)
	if decErr != nil {
		return &adapter.CallbackResult{
			VerifyStatus:     adapter.VerifySignFailed,
			AckHTTPStatus:    http.StatusBadRequest,
			AckBody:          "INVALID_JSON",
			AckContentType:   "text/plain; charset=utf-8",
			MaskedRawPayload: maskedPayload,
		}, fmt.Errorf("%w: %v", adapter.ErrWebhookSignInvalid, decErr)
	}

	bizType := req.BizType
	if bt := getInt8(payload, "biz_type"); bt != 0 {
		bizType = adapter.BizType(bt)
	}
	if bizType == 0 {
		bizType = adapter.BizPayin
	}

	amt := getDecimal(payload, "amount")
	actualAmt := getDecimal(payload, "actual_amount")
	if actualAmt.IsZero() && !amt.IsZero() {
		actualAmt = amt
	}
	successAmt := getDecimal(payload, "success_amount")
	failedAmt := getDecimal(payload, "failed_amount")
	stdStatus := adapter.StandardStatus(strings.ToUpper(getString(payload, "status")))
	if successAmt.IsZero() && (stdStatus == adapter.StatusSuccess || stdStatus == adapter.StatusOverpaid) {
		successAmt = actualAmt
	}

	eventType := getString(payload, "event_type")
	isConfirm := strings.EqualFold(eventType, "PAYOUT.ORDER.CREATE_CONFIRM") || strings.EqualFold(eventType, "payout.confirm")
	if isConfirm && stdStatus == "" {
		stdStatus = adapter.StatusPending
	}

	res := &adapter.CallbackResult{
		VerifyStatus:     adapter.VerifyPassed,
		BizType:          bizType,
		IsConfirm:        isConfirm,
		EventType:        eventType,
		OrderNo:          getString(payload, "order_no"),
		RefundNo:         getString(payload, "refund_no"),
		ChannelOrderNo:   getString(payload, "channel_order_no"),
		ChannelRefundNo:  getString(payload, "channel_refund_no"),
		ClaimToken:       getString(payload, "claim_token"),
		Status:           stdStatus,
		Amount:           amt,
		ActualAmount:     actualAmt,
		SuccessAmount:    successAmt,
		FailedAmount:     failedAmt,
		FeeAmount:        getDecimal(payload, "fee_amount"),
		Currency:         normalizeCurrency(getString(payload, "currency")),
		BankReferenceNo:  getString(payload, "bank_reference_no"),
		CardMasked:       getString(payload, "card_masked"),
		PaymentToken:     getString(payload, "payment_token"),
		AckHTTPStatus:    http.StatusOK,
		AckBody:          "SUCCESS",
		AckContentType:   "text/plain; charset=utf-8",
		RawCode:          firstNonEmpty(getString(payload, "raw_code"), "00"),
		RawMessage:       getString(payload, "raw_message"),
		MaskedRawPayload: maskedPayload,
	}

	if origCcy := normalizeCurrency(getString(payload, "original_currency")); origCcy != "" {
		res.FX = &adapter.FXInfo{
			OriginalCurrency: origCcy,
			OriginalAmount:   getDecimal(payload, "original_amount"),
			ExchangeRate:     getDecimal(payload, "exchange_rate"),
		}
	}
	if raw3ds, ok := payload["is_3ds"]; ok {
		if b, ok := raw3ds.(bool); ok {
			res.Is3DS = &b
		}
	}
	if paidStr := getString(payload, "paid_at"); paidStr != "" {
		if t, tErr := time.Parse(time.RFC3339, paidStr); tErr == nil {
			u := t.UTC()
			res.PaidAt = &u
		}
	}

	// 同步驱动沙盒内存状态机，使后续 QueryPayin/QueryPayout/GetPayoutReceipt 与回调结果一致
	a.syncStateFromCallback(res)
	return res, nil
}

// QueryBalance 查询沙盒指定币种的四维实时余额（Total / Available / Frozen / Unsettled）。
func (a *Adapter) QueryBalance(ctx context.Context, cred adapter.AccountCredentials, req adapter.BalanceRequest) (*adapter.BalanceResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if err := simulateDelay(ctx, cfg.SimulatedDelayMs); err != nil {
		return nil, err
	}

	ccy := normalizeCurrency(req.Currency)
	if ccy == "" {
		ccy = "USD"
	}

	a.mu.Lock()
	a.initBalancesLocked(cfg)
	bal := a.getOrCreateBalanceLocked(ccy)
	avail, frozen, unsettled := bal.Available, bal.Frozen, bal.Unsettled
	a.mu.Unlock()

	total := avail.Add(frozen).Add(unsettled)
	now := a.nowFunc()
	meta := buildTransportMeta("/sandbox/v1/balance/query", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
		map[string]any{"currency": ccy},
		map[string]any{"currency": ccy, "total": total.String(), "available": avail.String(), "frozen": frozen.String(), "unsettled": unsettled.String()})
	return &adapter.BalanceResponse{
		Currency:  ccy,
		Total:     total,
		Available: avail,
		Frozen:    frozen,
		Unsettled: unsettled,
		UpdatedAt: &now,
		Transport: meta,
	}, nil
}

// DownloadBill 从沙盒内存订单生成标准化对账明细，同时返回模拟临时下载链接（兼容两种对账模式）。
func (a *Adapter) DownloadBill(ctx context.Context, cred adapter.AccountCredentials, req adapter.BillRequest) (*adapter.BillResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if err := simulateDelay(ctx, cfg.SimulatedDelayMs); err != nil {
		return nil, err
	}

	billDate := strings.TrimSpace(req.BillDate)
	if billDate == "" {
		billDate = a.nowFunc().Format("2006-01-02")
	}
	filterCcy := normalizeCurrency(req.Currency)

	a.mu.RLock()
	items := make([]adapter.BillItem, 0, len(a.payins)+len(a.payouts))
	if req.BizType == 0 || req.BizType == adapter.BizPayin {
		for _, p := range a.payins {
			if filterCcy != "" && p.Currency != filterCcy {
				continue
			}
			settled := p.ActualAmount.Sub(p.FeeAmount)
			if settled.IsNegative() {
				settled = decimal.Zero
			}
			tradedAt := p.CreatedAt
			if p.PaidAt != nil {
				tradedAt = *p.PaidAt
			}
			items = append(items, adapter.BillItem{
				BizType:        adapter.BizPayin,
				OrderNo:        p.OrderNo,
				ChannelOrderNo: p.ChannelOrderNo,
				Status:         p.Status,
				Currency:       p.Currency,
				Amount:         p.Amount,
				FeeAmount:      p.FeeAmount,
				SettledAmount:  settled,
				TradedAt:       tradedAt,
			})
		}
	}
	if req.BizType == 0 || req.BizType == adapter.BizPayout {
		for _, p := range a.payouts {
			if filterCcy != "" && p.Currency != filterCcy {
				continue
			}
			tradedAt := p.CreatedAt
			if p.PaidAt != nil {
				tradedAt = *p.PaidAt
			}
			items = append(items, adapter.BillItem{
				BizType:         adapter.BizPayout,
				OrderNo:         p.OrderNo,
				ChannelOrderNo:  p.ChannelOrderNo,
				Status:          p.Status,
				Currency:        p.Currency,
				Amount:          p.Amount,
				FeeAmount:       p.FeeAmount,
				SettledAmount:   p.SuccessAmount,
				BankReferenceNo: p.BankReferenceNo,
				TradedAt:        tradedAt,
			})
		}
	}
	a.mu.RUnlock()

	sort.Slice(items, func(i, j int) bool {
		return items[i].OrderNo < items[j].OrderNo
	})

	exp := a.nowFunc().Add(1 * time.Hour)
	fileURL := fmt.Sprintf("https://sandbox.tradego.local/bills/%s_%s.csv?exp=%d", billDate, firstNonEmpty(filterCcy, "ALL"), exp.Unix())
	meta := buildTransportMeta("/sandbox/v1/reconcile/bill", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
		map[string]any{"bill_date": billDate, "currency": filterCcy},
		map[string]any{"count": len(items), "file_url": fileURL})

	return &adapter.BillResponse{
		BillDate:      billDate,
		Currency:      filterCcy,
		Items:         items,
		FileURL:       fileURL,
		FileExpiresAt: &exp,
		Transport:     meta,
	}, nil
}

// QueryExchangeRate 查询沙盒确定性实时参考汇率（零 float64 计算）。
func (a *Adapter) QueryExchangeRate(ctx context.Context, cred adapter.AccountCredentials, req adapter.QuoteRequest) (*adapter.QuoteResponse, error) {
	cfg, err := ParseConfig(cred)
	if err != nil {
		return nil, err
	}
	if err := simulateDelay(ctx, cfg.SimulatedDelayMs); err != nil {
		return nil, err
	}
	src := normalizeCurrency(req.SourceCurrency)
	dst := normalizeCurrency(req.TargetCurrency)
	if src == "" || dst == "" {
		return nil, fmt.Errorf("%w: source_currency and target_currency required", adapter.ErrInvalidRequest)
	}

	rate := lookupFXRate(src, dst)
	now := a.nowFunc()
	exp := now.Add(5 * time.Minute)
	meta := buildTransportMeta("/sandbox/v1/quote/rate", cfg.APIKey, http.StatusOK, cfg.SimulatedDelayMs,
		map[string]any{"source_currency": src, "target_currency": dst, "biz_type": req.BizType},
		map[string]any{"exchange_rate": rate.StringFixed(4)})

	return &adapter.QuoteResponse{
		SourceCurrency: src,
		TargetCurrency: dst,
		ExchangeRate:   rate,
		UpdatedAt:      &now,
		ExpiresAt:      &exp,
		Transport:      meta,
	}, nil
}

// --- 内部辅助方法 ---

func (a *Adapter) initBalancesLocked(cfg Config) {
	for rawCcy, rawAmt := range cfg.InitialBalances {
		ccy := normalizeCurrency(rawCcy)
		if _, exists := a.balances[ccy]; exists {
			continue
		}
		if amt, err := decimal.NewFromString(strings.TrimSpace(rawAmt)); err == nil {
			a.balances[ccy] = &sandboxBalance{
				Available: amt,
				Frozen:    decimal.Zero,
				Unsettled: decimal.Zero,
			}
		}
	}
}

func (a *Adapter) getOrCreateBalanceLocked(ccy string) *sandboxBalance {
	bal, ok := a.balances[ccy]
	if !ok {
		bal = &sandboxBalance{
			Available: defaultInitialBalance,
			Frozen:    decimal.Zero,
			Unsettled: decimal.Zero,
		}
		a.balances[ccy] = bal
	}
	return bal
}

func (a *Adapter) findPayinLocked(orderNo, channelOrderNo string) *sandboxPayin {
	if orderNo != "" {
		if rec, ok := a.payins[orderNo]; ok {
			return rec
		}
	}
	if channelOrderNo != "" {
		if ord, ok := a.payinByChannelNo[channelOrderNo]; ok {
			return a.payins[ord]
		}
	}
	return nil
}

func (a *Adapter) findRefundLocked(refundNo, channelRefundNo string) *sandboxRefund {
	if refundNo != "" {
		if rec, ok := a.refunds[refundNo]; ok {
			return rec
		}
	}
	if channelRefundNo != "" {
		if rn, ok := a.refundByChNo[channelRefundNo]; ok {
			return a.refunds[rn]
		}
	}
	return nil
}

func (a *Adapter) findPayoutLocked(orderNo, channelOrderNo string) *sandboxPayout {
	if orderNo != "" {
		if rec, ok := a.payouts[orderNo]; ok {
			return rec
		}
	}
	if channelOrderNo != "" {
		if ord, ok := a.payoutByChNo[channelOrderNo]; ok {
			return a.payouts[ord]
		}
	}
	return nil
}

func (a *Adapter) syncStateFromCallback(res *adapter.CallbackResult) {
	if res == nil || res.VerifyStatus != adapter.VerifyPassed || res.IsConfirm {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch res.BizType {
	case adapter.BizPayin:
		if rec := a.findPayinLocked(res.OrderNo, res.ChannelOrderNo); rec != nil {
			rec.Status = res.Status
			if res.ActualAmount.IsPositive() {
				rec.ActualAmount = res.ActualAmount
			}
			if res.PaidAt != nil {
				rec.PaidAt = res.PaidAt
			}
		}
	case adapter.BizPayout:
		if rec := a.findPayoutLocked(res.OrderNo, res.ChannelOrderNo); rec != nil {
			prev := rec.Status
			rec.Status = res.Status
			if res.SuccessAmount.IsPositive() {
				rec.SuccessAmount = res.SuccessAmount
			}
			if res.FailedAmount.IsPositive() {
				rec.FailedAmount = res.FailedAmount
			}
			if res.BankReferenceNo != "" {
				rec.BankReferenceNo = res.BankReferenceNo
			}
			if res.PaidAt != nil {
				rec.PaidAt = res.PaidAt
			}
			if res.Status.IsFinal() {
				rec.Unclaimed = false
				rec.Cancelable = false
			}
			// 若从 PENDING/UNKNOWN 转为终态，则同步结算冻结余额
			if prev == adapter.StatusPending || prev == adapter.StatusUnknown {
				bal := a.getOrCreateBalanceLocked(rec.Currency)
				if bal.Frozen.GreaterThanOrEqual(rec.Amount) {
					bal.Frozen = bal.Frozen.Sub(rec.Amount)
					if res.Status == adapter.StatusFinalFail {
						bal.Available = bal.Available.Add(rec.Amount)
					} else if res.Status == adapter.StatusPartialSuccess && res.FailedAmount.IsPositive() {
						bal.Available = bal.Available.Add(res.FailedAmount)
					}
				}
			}
		}
	case adapter.BizRefund:
		if ref := a.findRefundLocked(res.RefundNo, res.ChannelRefundNo); ref != nil {
			ref.Status = res.Status
			if res.PaidAt != nil {
				ref.RefundedAt = res.PaidAt
			}
		}
	}
}

func buildSandboxCheckout(orderNo, method string, mode adapter.IntegrationMode, now time.Time, expireSeconds int64) *adapter.CheckoutAction {
	if expireSeconds <= 0 {
		expireSeconds = 1800
	}
	exp := now.Add(time.Duration(expireSeconds) * time.Second)
	action := &adapter.CheckoutAction{
		Type:        adapter.ActionRedirectURL,
		RedirectURL: "https://sandbox.tradego.local/checkout/" + orderNo,
		ClientToken: "sbx_client_tok_" + orderNo,
		ExpiresAt:   &exp,
	}
	if mode == adapter.ModeComponent {
		action.Type = adapter.ActionSDKToken
	}
	switch method {
	case "PIX", "QRIS", "PROMPTPAY":
		action.Type = adapter.ActionQRCode
		action.QRCode = "00020126580014BR.GOV.BCB.PIX0136SBX-" + orderNo + "5802BR6304ABCD"
	case "VA", "BANK_TRANSFER":
		action.Type = adapter.ActionVirtualAccount
		action.BankTransfer = &adapter.BankTransferInfo{
			BankCode:      "SBX_BANK",
			BankName:      "Sandbox Virtual Bank",
			AccountNo:     "8808" + orderNo,
			AccountName:   "TRADEGO SANDBOX ESCROW",
			ReferenceCode: "REF-" + orderNo,
			Remark:        orderNo,
			ExpiresAt:     &exp,
		}
	}
	return action
}

func payinToResponse(rec *sandboxPayin, meta adapter.TransportMeta) *adapter.PayinResponse {
	return &adapter.PayinResponse{
		ChannelOrderNo: rec.ChannelOrderNo,
		Status:         rec.Status,
		Amount:         rec.Amount,
		ActualAmount:   rec.ActualAmount,
		FeeAmount:      rec.FeeAmount,
		Currency:       rec.Currency,
		FX:             rec.FX,
		Checkout:       rec.Checkout,
		CardMasked:     rec.CardMasked,
		PaymentToken:   rec.PaymentToken,
		Is3DS:          rec.Is3DS,
		PaidAt:         rec.PaidAt,
		Error:          rec.Err,
		Transport:      meta,
	}
}

func refundToResponse(ref *sandboxRefund, meta adapter.TransportMeta) *adapter.RefundResponse {
	return &adapter.RefundResponse{
		ChannelRefundNo:  ref.ChannelRefundNo,
		Status:           ref.Status,
		RefundAmount:     ref.Amount,
		FeeAmount:        ref.FeeAmount,
		Currency:         ref.Currency,
		PaymentReference: ref.PaymentReference,
		RefundedAt:       ref.RefundedAt,
		Error:            ref.Err,
		Transport:        meta,
	}
}

func payoutToResponse(rec *sandboxPayout, meta adapter.TransportMeta) *adapter.PayoutResponse {
	return &adapter.PayoutResponse{
		ChannelOrderNo:  rec.ChannelOrderNo,
		Status:          rec.Status,
		Amount:          rec.Amount,
		SuccessAmount:   rec.SuccessAmount,
		FailedAmount:    rec.FailedAmount,
		FeeAmount:       rec.FeeAmount,
		Currency:        rec.Currency,
		BankReferenceNo: rec.BankReferenceNo,
		ClaimURL:        rec.ClaimURL,
		ClaimToken:      rec.ClaimToken,
		Unclaimed:       rec.Unclaimed,
		Cancelable:      rec.Cancelable,
		PaidAt:          rec.PaidAt,
		Error:           rec.Err,
		Transport:       meta,
	}
}

func buildPayinReqAudit(cfg Config, req adapter.PayinRequest) map[string]any {
	m := map[string]any{
		"merchant_id": cfg.MerchantID,
		"api_key":     cfg.APIKey, // 审计脱敏应将其置为 [REDACTED]
		"order_no":    req.OrderNo,
		"method_code": req.MethodCode,
		"currency":    normalizeCurrency(req.Currency),
		"amount":      req.Amount.String(),
		"preauth":     req.Preauth,
	}
	if req.Card != nil {
		m["card_number"] = req.Card.Number // 审计脱敏应将其置为 [REDACTED]
		m["cvv"] = req.Card.CVV            // 审计脱敏应将其置为 [REDACTED]
	}
	return m
}

func buildPayoutReqAudit(cfg Config, req adapter.PayoutRequest) map[string]any {
	return map[string]any{
		"merchant_id": cfg.MerchantID,
		"api_key":     cfg.APIKey,
		"order_no":    req.OrderNo,
		"currency":    normalizeCurrency(req.Currency),
		"amount":      req.Amount.String(),
		"bank_code":   req.Beneficiary.BankCode,
		"account_no":  mask.CardPAN(req.Beneficiary.AccountNo),
	}
}

func buildTransportMeta(endpoint, apiKey string, httpStatus int, upstreamMs int64, reqObj, respObj map[string]any) adapter.TransportMeta {
	headers := make(http.Header)
	headers.Set("Authorization", "Bearer "+apiKey)
	headers.Set("X-API-Key", apiKey)
	headers.Set("Content-Type", "application/json; charset=utf-8")

	reqBytes, _ := json.Marshal(reqObj)
	respBytes, _ := json.Marshal(respObj)
	return adapter.TransportMeta{
		HTTPStatus:     httpStatus,
		UpstreamMs:     upstreamMs,
		Endpoint:       endpoint,
		MaskedHeaders:  adapter.MaskHeaders(headers),
		MaskedRequest:  adapter.MaskJSONBytes(reqBytes),
		MaskedResponse: adapter.MaskJSONBytes(respBytes),
	}
}

func timeoutNormalizedError(msg string) *adapter.NormalizedError {
	return &adapter.NormalizedError{
		StdCode:       "UPSTREAM_TIMEOUT",
		Category:      adapter.ErrCategoryChannel,
		IsFinalFail:   false,
		AllowFailover: true,
		RawCode:       "SBX_TIMEOUT",
		RawMessage:    msg,
	}
}

func computeHMACSHA256(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func lookupFXRate(src, dst string) decimal.Decimal {
	if src == dst {
		return decimal.NewFromInt(1)
	}
	if r, ok := defaultFXRates[src+":"+dst]; ok {
		if d, err := decimal.NewFromString(r); err == nil {
			return d
		}
	}
	if r, ok := defaultFXRates[dst+":"+src]; ok {
		if d, err := decimal.NewFromString(r); err == nil && d.IsPositive() {
			return decimal.NewFromInt(1).DivRound(d, 6)
		}
	}
	return decimal.NewFromInt(1)
}

// buildReceiptPNG 生成一张真实合法的 PNG 回执示例图片，可供前端 <img> 直接渲染与单测解码校验。
func buildReceiptPNG() ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, 160, 80))
	bg := color.RGBA{R: 245, G: 248, B: 255, A: 255}
	accent := color.RGBA{R: 37, G: 99, B: 235, A: 255}
	for y := 0; y < 80; y++ {
		for x := 0; x < 160; x++ {
			if y < 16 {
				img.Set(x, y, accent)
			} else {
				img.Set(x, y, bg)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// buildMinimalReceiptPDF 构造带标准 PDF 文件头的沙盒电子回执 PDF 字节流。
func buildMinimalReceiptPDF(rec *sandboxPayout, amount decimal.Decimal, issuedAt time.Time) []byte {
	content := fmt.Sprintf(
		"%%PDF-1.4\n%% TradeGo Sandbox Payout Receipt\n%% Order: %s\n%% ChannelOrder: %s\n%% UTR: %s\n%% Amount: %s %s\n%% IssuedAt: %s\n%%%%EOF\n",
		rec.OrderNo, rec.ChannelOrderNo, rec.BankReferenceNo, amount.StringFixed(2), rec.Currency, issuedAt.Format(time.RFC3339),
	)
	return []byte(content)
}

func simulateDelay(ctx context.Context, delayMs int64) error {
	if delayMs <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(time.Duration(delayMs) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func normalizeCurrency(ccy string) string {
	return strings.ToUpper(strings.TrimSpace(ccy))
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func getString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch tv := v.(type) {
	case string:
		return strings.TrimSpace(tv)
	case json.Number:
		return tv.String()
	default:
		return fmt.Sprint(tv)
	}
}

func getInt8(m map[string]any, key string) int8 {
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	switch tv := v.(type) {
	case json.Number:
		if i, err := tv.Int64(); err == nil {
			return int8(i)
		}
	case string:
		if i, err := strconv.ParseInt(strings.TrimSpace(tv), 10, 8); err == nil {
			return int8(i)
		}
	}
	return 0
}

func getDecimal(m map[string]any, key string) decimal.Decimal {
	s := getString(m, key)
	if s == "" {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero
	}
	return d
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
