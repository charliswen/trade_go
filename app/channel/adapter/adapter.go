// Package adapter 定义所有上游支付渠道（PSP）适配器的统一接口、请求/响应模型与标准化状态机。
// 架构红线：仅 channel 服务及其内部 adapter 包允许对外发起上游 HTTP 请求，
// payin/payout 等业务域严禁直接 import 或调用任何 adapter，必须统一经由 channel-rpc 交互。
package adapter

import (
	"context"
	"net/http"

	"github.com/shopspring/decimal"
)

// StandardStatus 将各上游渠道异构的返回码与状态统一映射为平台标准状态。
// 资金安全铁律：遇到网络超时、HTTP 5xx 或未映射的上游状态码时，必须返回 StatusUnknown，
// 严禁返回 StatusFinalFail，以防触发代付单误解冻或重复退回商户余额。
type StandardStatus string

const (
	StatusPending        StandardStatus = "PENDING"         // 上游已受理/处理中
	StatusSuccess        StandardStatus = "SUCCESS"         // 明确终态成功
	StatusPartialSuccess StandardStatus = "PARTIAL_SUCCESS" // 部分成功（需记录成功/失败金额）
	StatusFinalFail      StandardStatus = "FINAL_FAIL"      // 明确终态失败（仅上游给出确定失败码时返回）
	StatusUnknown        StandardStatus = "UNKNOWN"         // 状态不明（超时/异常/未映射码，需后续查单核实）
)

// AccountCredentials 封装由 channel 服务解密后的上游子商户（MID）凭证与出口代理配置。
type AccountCredentials struct {
	ChannelCode string // 渠道编码（如 stripe / adyen / mock_psp）
	AccountCode string // 通道子商户账号编码（MID）
	ConfigJSON  []byte // 由 t_channel_account.config_ciphertext 解密得到的密钥与扩展配置 JSON
	CallbackURL string // 异步回调通知地址
	ReturnURL   string // 同步前端回跳地址
	EgressProxy string // 可选出口代理地址（HTTP/SOCKS5）
}

// PayinRequest 统一下单代收请求参数。
type PayinRequest struct {
	OrderNo     string          // 平台代收订单号（PI 开头）
	MethodCode  string          // 支付方式编码（如 CARD / PIX / GCASH）
	CountryCode string          // 两位 ISO 国家码（大写）
	Currency    string          // 三位 ISO 币种码（大写）
	MinorUnit   int32           // 币种最小精度位数（如 USD=2，JPY=0）
	Amount      decimal.Decimal // 交易金额（主币种单位，严禁使用 float64）
	ClientIP    string          // 付款人客户端 IP
	ReturnURL   string          // 支付完成后同步跳转地址
	NotifyURL   string          // 异步回调地址
	Extra       map[string]any  // 渠道差异化扩展字段（如持卡人信息、收银台语言）
}

// PayinResponse 统一下单或查单代收响应结果。
type PayinResponse struct {
	ChannelOrderNo string         // 上游渠道返回的交易单号
	Status         StandardStatus // 映射后的标准状态
	PayURL         string         // 收银台跳转链接或二维码内容
	CheckoutParams map[string]any // 直连/SDK 收银台所需的扩展参数
	RawCode        string         // 上游原始返回码
	RawMessage     string         // 上游原始提示文案
	RawRequest     string         // 已脱敏的请求原文（用于审计落库）
	RawResponse    string         // 已脱敏的响应原文（用于审计落库）
	HTTPStatus     int            // 上游 HTTP 状态码
}

// PayoutRequest 统一发起代付（下发）请求参数。
type PayoutRequest struct {
	OrderNo     string          // 平台代付订单号（PO 开头）
	MethodCode  string          // 代付方式编码（如 BANK_TRANSFER / PIX）
	CountryCode string          // 两位 ISO 国家码
	Currency    string          // 三位 ISO 币种码
	MinorUnit   int32           // 币种最小精度位数
	Amount      decimal.Decimal // 代付金额
	BankCode    string          // 收款银行编码
	AccountNo   string          // 收款账号/银行卡号/钱包号
	AccountName string          // 收款人姓名
	NotifyURL   string          // 异步回调地址
	Extra       map[string]any  // 渠道差异化扩展字段（如 IFSC、支行名、证件号）
}

// PayoutResponse 统一发起或查询代付响应结果。
type PayoutResponse struct {
	ChannelOrderNo string          // 上游代付单号
	Status         StandardStatus  // 映射后的标准状态
	SuccessAmount  decimal.Decimal // 已成功出款金额（部分成功场景）
	FailedAmount   decimal.Decimal // 明确失败金额（部分成功场景）
	RawCode        string          // 上游原始返回码
	RawMessage     string          // 上游原始提示文案
	RawRequest     string          // 已脱敏的请求原文
	RawResponse    string          // 已脱敏的响应原文
	HTTPStatus     int             // 上游 HTTP 状态码
}

// RefundRequest 统一发起代收退款请求参数。
type RefundRequest struct {
	RefundNo       string          // 平台退款单号（RF 开头）
	OrderNo        string          // 原平台代收单号
	ChannelOrderNo string          // 原上游渠道单号
	Currency       string          // 退款币种
	MinorUnit      int32           // 币种最小精度位数
	Amount         decimal.Decimal // 退款金额
	Reason         string          // 退款原因
}

// RefundResponse 统一代收退款响应结果。
type RefundResponse struct {
	ChannelRefundNo string         // 上游退款单号
	Status          StandardStatus // 映射后的标准状态
	RawCode         string         // 上游原始返回码
	RawMessage      string         // 上游原始提示文案
	RawRequest      string         // 已脱敏的请求原文
	RawResponse     string         // 已脱敏的响应原文
	HTTPStatus      int            // 上游 HTTP 状态码
}

// CallbackResult 统一的上游 Webhook 验签与解析结果。
type CallbackResult struct {
	BizType        int8            // 业务类型（1:代收 2:代付 3:退款）
	OrderNo        string          // 平台订单号
	ChannelOrderNo string          // 上游渠道订单号
	Status         StandardStatus  // 映射后的标准状态
	Amount         decimal.Decimal // 订单总金额
	SuccessAmount  decimal.Decimal // 实际成功金额
	Currency       string          // 币种
	AckBody        string          // 上游要求的回执响应体（例如 "SUCCESS" 或 "ok"）
	AckContentType string          // 回执响应的 Content-Type
	RawCode        string          // 上游原始状态码
}

// BalanceResponse 统一的上游渠道账户余额查询结果。
type BalanceResponse struct {
	Currency  string          // 币种
	Available decimal.Decimal // 可用余额
	Frozen    decimal.Decimal // 冻结余额
	Pending   decimal.Decimal // 在途/待结算余额
}

// ChannelAdapter 是上游 PSP 接入的唯一标准契约，具体实现全部位于 app/channel/adapter/* 下。
type ChannelAdapter interface {
	// Code 返回适配器唯一标识（小写，对应 t_channel.adapter_code）。
	Code() string
	// CreatePayin 发起上游代收下单。
	CreatePayin(ctx context.Context, cred AccountCredentials, req PayinRequest) (*PayinResponse, error)
	// QueryPayin 主动向上游查询代收订单状态。
	QueryPayin(ctx context.Context, cred AccountCredentials, orderNo, channelOrderNo string) (*PayinResponse, error)
	// CreateRefund 向上游发起代收退款。
	CreateRefund(ctx context.Context, cred AccountCredentials, req RefundRequest) (*RefundResponse, error)
	// CreatePayout 发起上游代付出款。
	CreatePayout(ctx context.Context, cred AccountCredentials, req PayoutRequest) (*PayoutResponse, error)
	// QueryPayout 主动向上游查询代付订单状态。
	QueryPayout(ctx context.Context, cred AccountCredentials, orderNo, channelOrderNo string) (*PayoutResponse, error)
	// ParseCallback 校验上游异步通知签名并解析为标准化 CallbackResult。
	ParseCallback(ctx context.Context, cred AccountCredentials, headers http.Header, body []byte) (*CallbackResult, error)
	// QueryBalance 查询上游渠道账户实时余额。
	QueryBalance(ctx context.Context, cred AccountCredentials, currency string) (*BalanceResponse, error)
}
