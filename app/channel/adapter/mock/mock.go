// Package mock 提供确定性的本地/CI 模拟上游 PSP 适配器（mock_psp），
// 用于在无外网环境下完成下单、查单、退款、回调解析与余额查询的端到端联调和自动化测试。
package mock

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/channel/adapter"
)

// Adapter 实现 adapter.ChannelAdapter 接口的模拟渠道适配器。
type Adapter struct{}

// New 创建模拟渠道适配器实例。
func New() *Adapter { return &Adapter{} }

// Code 返回模拟适配器固定编码 "mock_psp"。
func (a *Adapter) Code() string { return "mock_psp" }

// CreatePayin 模拟代收下单，直接返回受理中状态与本地模拟收银台链接。
func (a *Adapter) CreatePayin(_ context.Context, _ adapter.AccountCredentials, req adapter.PayinRequest) (*adapter.PayinResponse, error) {
	return &adapter.PayinResponse{
		ChannelOrderNo: "MOCK_PI_" + req.OrderNo,
		Status:         adapter.StatusPending,
		PayURL:         "https://checkout.mock.local/pay/" + req.OrderNo,
		RawCode:        "00",
		RawMessage:     "accepted",
		HTTPStatus:     http.StatusOK,
	}, nil
}

// QueryPayin 模拟代收查单，返回明确支付成功。
func (a *Adapter) QueryPayin(_ context.Context, _ adapter.AccountCredentials, orderNo, channelOrderNo string) (*adapter.PayinResponse, error) {
	return &adapter.PayinResponse{
		ChannelOrderNo: channelOrderNo,
		Status:         adapter.StatusSuccess,
		RawCode:        "00",
		RawMessage:     "paid:" + orderNo,
		HTTPStatus:     http.StatusOK,
	}, nil
}

// CreateRefund 模拟代收退款，直接返回退款成功。
func (a *Adapter) CreateRefund(_ context.Context, _ adapter.AccountCredentials, req adapter.RefundRequest) (*adapter.RefundResponse, error) {
	return &adapter.RefundResponse{
		ChannelRefundNo: "MOCK_RF_" + req.RefundNo,
		Status:          adapter.StatusSuccess,
		RawCode:         "00",
		RawMessage:      "refunded",
		HTTPStatus:      http.StatusOK,
	}, nil
}

// CreatePayout 模拟代付受理，返回处理中状态。
func (a *Adapter) CreatePayout(_ context.Context, _ adapter.AccountCredentials, req adapter.PayoutRequest) (*adapter.PayoutResponse, error) {
	return &adapter.PayoutResponse{
		ChannelOrderNo: "MOCK_PO_" + req.OrderNo,
		Status:         adapter.StatusPending,
		RawCode:        "00",
		RawMessage:     "processing",
		HTTPStatus:     http.StatusOK,
	}, nil
}

// QueryPayout 模拟代付查单，返回出款成功。
func (a *Adapter) QueryPayout(_ context.Context, _ adapter.AccountCredentials, orderNo, channelOrderNo string) (*adapter.PayoutResponse, error) {
	return &adapter.PayoutResponse{
		ChannelOrderNo: channelOrderNo,
		Status:         adapter.StatusSuccess,
		RawCode:        "00",
		RawMessage:     "disbursed:" + orderNo,
		HTTPStatus:     http.StatusOK,
	}, nil
}

// ParseCallback 解析模拟渠道的 JSON 回调报文并转换为标准 CallbackResult。
func (a *Adapter) ParseCallback(_ context.Context, _ adapter.AccountCredentials, _ http.Header, body []byte) (*adapter.CallbackResult, error) {
	var payload struct {
		BizType        int8   `json:"biz_type"`
		OrderNo        string `json:"order_no"`
		ChannelOrderNo string `json:"channel_order_no"`
		Status         string `json:"status"`
		Amount         string `json:"amount"`
		Currency       string `json:"currency"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("mock_psp: invalid callback json: %w", err)
	}
	amt, _ := decimal.NewFromString(payload.Amount)
	return &adapter.CallbackResult{
		BizType:        payload.BizType,
		OrderNo:        payload.OrderNo,
		ChannelOrderNo: payload.ChannelOrderNo,
		Status:         adapter.StandardStatus(payload.Status),
		Amount:         amt,
		SuccessAmount:  amt,
		Currency:       payload.Currency,
		AckBody:        "SUCCESS",
		AckContentType: "text/plain; charset=utf-8",
		RawCode:        "00",
	}, nil
}

// QueryBalance 模拟查询上游账户余额，返回固定的 100000 可用余额。
func (a *Adapter) QueryBalance(_ context.Context, _ adapter.AccountCredentials, currency string) (*adapter.BalanceResponse, error) {
	return &adapter.BalanceResponse{
		Currency:  currency,
		Available: decimal.NewFromInt(100000),
		Frozen:    decimal.Zero,
		Pending:   decimal.Zero,
	}, nil
}
