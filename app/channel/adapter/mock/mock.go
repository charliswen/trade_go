// Package mock 提供极简、无状态的本地/CI 模拟上游 PSP 适配器（mock_psp），
// 用于向后兼容基础联调与轻量单测；完整状态机与全异常场景联调请使用 sandbox_psp。
package mock

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/channel/adapter"
)

// 编译期契约断言。
var _ adapter.ChannelAdapter = (*Adapter)(nil)

// Adapter 实现 adapter.ChannelAdapter 接口的极简模拟渠道适配器。
type Adapter struct{}

// New 创建模拟渠道适配器实例。
func New() *Adapter { return &Adapter{} }

// Code 返回模拟适配器固定编码 "mock_psp"。
func (a *Adapter) Code() string { return "mock_psp" }

// Metadata 返回极简模拟通道的元数据与能力矩阵。
func (a *Adapter) Metadata() adapter.ChannelMetadata {
	return adapter.ChannelMetadata{
		Code:        "mock_psp",
		Name:        "Mock PSP (Stateless)",
		ChannelType: adapter.ChannelTypeSandbox,
		Description: "极简无状态模拟通道，适用于轻量冒烟测试与向后兼容",
		Capabilities: adapter.ChannelCapabilities{
			SupportsPayin:         true,
			SupportsPayout:        true,
			SupportsPayoutCancel:  true,
			SupportsPayoutReceipt: true,
			SupportsRefund:        true,
			SupportsBalance:       true,
		},
		SupportedMethods:    []string{"CARD", "PIX", "BANK_TRANSFER"},
		SupportedCurrencies: []string{"*"},
		SupportedCountries:  []string{"*"},
		ConfigSchema: []adapter.ConfigFieldSpec{
			{
				Key:         "secret_key",
				Name:        "模拟通道密钥",
				FieldType:   adapter.FieldTypePassword,
				Required:    false,
				Secret:      true,
				Display:     true,
				Description: "可选模拟密钥（无状态冒烟通道可留空）",
			},
		},
		TradeWays: []adapter.TradeWaySpec{
			{BizType: adapter.BizPayin, MethodCode: "CARD", Name: "Mock-国际卡", DisplayName: "Card"},
			{BizType: adapter.BizPayin, MethodCode: "PIX", Name: "Mock-PIX", DisplayName: "PIX"},
			{BizType: adapter.BizPayout, MethodCode: "BANK_TRANSFER", Name: "Mock-银行代付", DisplayName: "Bank Transfer"},
		},
	}
}

// CreatePayin 模拟代收下单，直接返回受理中状态与本地模拟收银台链接。
func (a *Adapter) CreatePayin(_ context.Context, _ adapter.AccountCredentials, req adapter.PayinRequest) (*adapter.PayinResponse, error) {
	payURL := "https://checkout.mock.local/pay/" + req.OrderNo
	return &adapter.PayinResponse{
		ChannelOrderNo: "MOCK_PI_" + req.OrderNo,
		Status:         adapter.StatusPending,
		Amount:         req.Amount,
		Currency:       strings.ToUpper(strings.TrimSpace(req.Currency)),
		Checkout: &adapter.CheckoutAction{
			Type:        adapter.ActionRedirectURL,
			RedirectURL: payURL,
		},
		Transport: adapter.TransportMeta{
			HTTPStatus: http.StatusOK,
			Endpoint:   "/mock/payin/create",
		},
	}, nil
}

// QueryPayin 模拟代收查单，返回明确支付成功。
func (a *Adapter) QueryPayin(_ context.Context, _ adapter.AccountCredentials, req adapter.QueryPayinRequest) (*adapter.PayinResponse, error) {
	now := time.Now().UTC()
	return &adapter.PayinResponse{
		ChannelOrderNo: req.ChannelOrderNo,
		Status:         adapter.StatusSuccess,
		Currency:       strings.ToUpper(strings.TrimSpace(req.Currency)),
		PaidAt:         &now,
		Transport: adapter.TransportMeta{
			HTTPStatus: http.StatusOK,
			Endpoint:   "/mock/payin/query",
		},
	}, nil
}

// CreateRefund 模拟代收退款，直接返回退款成功。
func (a *Adapter) CreateRefund(_ context.Context, _ adapter.AccountCredentials, req adapter.RefundRequest) (*adapter.RefundResponse, error) {
	now := time.Now().UTC()
	return &adapter.RefundResponse{
		ChannelRefundNo: "MOCK_RF_" + req.RefundNo,
		Status:          adapter.StatusSuccess,
		RefundAmount:    req.Amount,
		Currency:        strings.ToUpper(strings.TrimSpace(req.Currency)),
		RefundedAt:      &now,
		Transport: adapter.TransportMeta{
			HTTPStatus: http.StatusOK,
			Endpoint:   "/mock/refund/create",
		},
	}, nil
}

// QueryRefund 模拟退款查单，返回退款成功。
func (a *Adapter) QueryRefund(_ context.Context, _ adapter.AccountCredentials, req adapter.QueryRefundRequest) (*adapter.RefundResponse, error) {
	now := time.Now().UTC()
	chRefNo := req.ChannelRefundNo
	if chRefNo == "" {
		chRefNo = "MOCK_RF_" + req.RefundNo
	}
	return &adapter.RefundResponse{
		ChannelRefundNo: chRefNo,
		Status:          adapter.StatusSuccess,
		Currency:        strings.ToUpper(strings.TrimSpace(req.Currency)),
		RefundedAt:      &now,
		Transport: adapter.TransportMeta{
			HTTPStatus: http.StatusOK,
			Endpoint:   "/mock/refund/query",
		},
	}, nil
}

// CreatePayout 模拟代付受理，返回处理中状态。
func (a *Adapter) CreatePayout(_ context.Context, _ adapter.AccountCredentials, req adapter.PayoutRequest) (*adapter.PayoutResponse, error) {
	return &adapter.PayoutResponse{
		ChannelOrderNo:  "MOCK_PO_" + req.OrderNo,
		Status:          adapter.StatusPending,
		Amount:          req.Amount,
		Currency:        strings.ToUpper(strings.TrimSpace(req.Currency)),
		BankReferenceNo: "MOCK_UTR_" + req.OrderNo,
		Transport: adapter.TransportMeta{
			HTTPStatus: http.StatusOK,
			Endpoint:   "/mock/payout/create",
		},
	}, nil
}

// QueryPayout 模拟代付查单，返回出款成功。
func (a *Adapter) QueryPayout(_ context.Context, _ adapter.AccountCredentials, req adapter.QueryPayoutRequest) (*adapter.PayoutResponse, error) {
	now := time.Now().UTC()
	return &adapter.PayoutResponse{
		ChannelOrderNo:  req.ChannelOrderNo,
		Status:          adapter.StatusSuccess,
		Currency:        strings.ToUpper(strings.TrimSpace(req.Currency)),
		BankReferenceNo: "MOCK_UTR_" + req.OrderNo,
		PaidAt:          &now,
		Transport: adapter.TransportMeta{
			HTTPStatus: http.StatusOK,
			Endpoint:   "/mock/payout/query",
		},
	}, nil
}

// CancelPayout 模拟代付订单取消，直接返回确认取消。
func (a *Adapter) CancelPayout(_ context.Context, _ adapter.AccountCredentials, req adapter.CancelPayoutRequest) (*adapter.CancelPayoutResponse, error) {
	return &adapter.CancelPayoutResponse{
		ChannelOrderNo: req.ChannelOrderNo,
		Status:         adapter.StatusFinalFail,
		Cancelled:      true,
		Transport: adapter.TransportMeta{
			HTTPStatus: http.StatusOK,
			Endpoint:   "/mock/payout/cancel",
		},
	}, nil
}

// GetPayoutReceipt 模拟获取代付回执单，返回静态模拟外链与结构化信息。
func (a *Adapter) GetPayoutReceipt(_ context.Context, _ adapter.AccountCredentials, req adapter.PayoutReceiptRequest) (*adapter.PayoutReceiptResponse, error) {
	now := time.Now().UTC()
	exp := now.Add(1 * time.Hour)
	return &adapter.PayoutReceiptResponse{
		ChannelOrderNo:  req.ChannelOrderNo,
		BankReferenceNo: "MOCK_UTR_" + req.OrderNo,
		ReceiptType:     adapter.ReceiptTypeURL,
		ContentType:     "application/pdf",
		FileName:        "mock_receipt_" + req.OrderNo + ".pdf",
		ReceiptURL:      "https://receipt.mock.local/payout/" + req.OrderNo + ".pdf",
		URLExpiresAt:    &exp,
		StructuredData: map[string]any{
			"order_no": req.OrderNo,
			"status":   string(adapter.StatusSuccess),
		},
		IssuedAt: &now,
		Transport: adapter.TransportMeta{
			HTTPStatus: http.StatusOK,
			Endpoint:   "/mock/payout/receipt",
		},
	}, nil
}

// ParseCallback 解析模拟渠道的 JSON 回调报文并转换为标准 CallbackResult。
func (a *Adapter) ParseCallback(_ context.Context, cred adapter.AccountCredentials, req adapter.CallbackRequest) (*adapter.CallbackResult, error) {
	if !adapter.VerifyWebhookIP(req.SourceIP, cred.WebhookIPWhitelist) {
		return &adapter.CallbackResult{
			VerifyStatus:   adapter.VerifyIPRejected,
			AckHTTPStatus:  http.StatusForbidden,
			AckBody:        "FORBIDDEN",
			AckContentType: "text/plain; charset=utf-8",
		}, fmt.Errorf("%w: ip=%q", adapter.ErrWebhookIPDenied, req.SourceIP)
	}
	var payload struct {
		BizType        int8   `json:"biz_type"`
		OrderNo        string `json:"order_no"`
		ChannelOrderNo string `json:"channel_order_no"`
		Status         string `json:"status"`
		Amount         string `json:"amount"`
		Currency       string `json:"currency"`
	}
	if err := json.Unmarshal(req.RawBody, &payload); err != nil {
		return &adapter.CallbackResult{
			VerifyStatus:   adapter.VerifySignFailed,
			AckHTTPStatus:  http.StatusBadRequest,
			AckBody:        "INVALID_JSON",
			AckContentType: "text/plain; charset=utf-8",
		}, fmt.Errorf("mock_psp: invalid callback json: %w", err)
	}
	amt, _ := decimal.NewFromString(payload.Amount)
	bizType := adapter.BizType(payload.BizType)
	if bizType == 0 {
		bizType = req.BizType
	}
	return &adapter.CallbackResult{
		VerifyStatus:     adapter.VerifyPassed,
		BizType:          bizType,
		OrderNo:          payload.OrderNo,
		ChannelOrderNo:   payload.ChannelOrderNo,
		Status:           adapter.StandardStatus(strings.ToUpper(payload.Status)),
		Amount:           amt,
		ActualAmount:     amt,
		SuccessAmount:    amt,
		Currency:         strings.ToUpper(strings.TrimSpace(payload.Currency)),
		AckHTTPStatus:    http.StatusOK,
		AckBody:          "SUCCESS",
		AckContentType:   "text/plain; charset=utf-8",
		RawCode:          "00",
		MaskedRawPayload: adapter.MaskJSONBytes(req.RawBody),
	}, nil
}

// QueryBalance 模拟查询上游账户四维余额，返回固定的 100000 可用余额。
func (a *Adapter) QueryBalance(_ context.Context, _ adapter.AccountCredentials, req adapter.BalanceRequest) (*adapter.BalanceResponse, error) {
	now := time.Now().UTC()
	avail := decimal.NewFromInt(100000)
	return &adapter.BalanceResponse{
		Currency:  strings.ToUpper(strings.TrimSpace(req.Currency)),
		Total:     avail,
		Available: avail,
		Frozen:    decimal.Zero,
		Unsettled: decimal.Zero,
		UpdatedAt: &now,
		Transport: adapter.TransportMeta{
			HTTPStatus: http.StatusOK,
			Endpoint:   "/mock/balance/query",
		},
	}, nil
}
