// Package adapter 定义所有上游支付渠道（PSP）适配器的统一接口、元数据定义、标准化模型与公共工具。
// 架构红线：仅 channel 服务及其内部 adapter 包允许对外发起上游 HTTP 请求，
// payin/payout 等业务域严禁直接 import 或调用任何 adapter，必须统一经由 channel-rpc 交互。
package adapter

import "context"

// ChannelAdapter 是上游 PSP 接入的唯一核心标准契约，具体实现全部位于 app/channel/adapter/* 下。
// 所有通道适配器均需实现这 12 个核心方法；若某通道不支持其中某项能力（如不支持代付取消或退款），
// 应返回 ErrNotSupported 并在 Metadata().Capabilities 中如实声明。
type ChannelAdapter interface {
	// Code 返回适配器唯一标识（小写，对应 t_channel.adapter_code）。
	Code() string
	// Metadata 返回通道的静态定义、分类及能力声明矩阵。
	Metadata() ChannelMetadata
	// CreatePayin 发起上游代收下单。
	CreatePayin(ctx context.Context, cred AccountCredentials, req PayinRequest) (*PayinResponse, error)
	// QueryPayin 主动向上游查询代收订单状态。
	QueryPayin(ctx context.Context, cred AccountCredentials, req QueryPayinRequest) (*PayinResponse, error)
	// CreateRefund 向上游发起代收退款。
	CreateRefund(ctx context.Context, cred AccountCredentials, req RefundRequest) (*RefundResponse, error)
	// QueryRefund 主动向上游查询代收退款状态（部分通道退款申请响应非终态，必须以查单或回调为准）。
	QueryRefund(ctx context.Context, cred AccountCredentials, req QueryRefundRequest) (*RefundResponse, error)
	// CreatePayout 发起上游代付出款。
	CreatePayout(ctx context.Context, cred AccountCredentials, req PayoutRequest) (*PayoutResponse, error)
	// QueryPayout 主动向上游查询代付订单状态。
	QueryPayout(ctx context.Context, cred AccountCredentials, req QueryPayoutRequest) (*PayoutResponse, error)
	// CancelPayout 请求上游取消尚未出款的代付订单；超时或异常时必须返回 UNKNOWN，绝不可误判取消成功。
	CancelPayout(ctx context.Context, cred AccountCredentials, req CancelPayoutRequest) (*CancelPayoutResponse, error)
	// GetPayoutReceipt 获取代付订单回执单（电子水单/凭证），支持 URL、图像或 PDF Base64、HTML 与结构化形态。
	GetPayoutReceipt(ctx context.Context, cred AccountCredentials, req PayoutReceiptRequest) (*PayoutReceiptResponse, error)
	// ParseCallback 校验上游异步通知（来源 IP 白名单、防重放与签名）并解析为标准化 CallbackResult。
	ParseCallback(ctx context.Context, cred AccountCredentials, req CallbackRequest) (*CallbackResult, error)
	// QueryBalance 查询上游渠道账户实时四维余额（总余额/可用/冻结/待结算）。
	QueryBalance(ctx context.Context, cred AccountCredentials, req BalanceRequest) (*BalanceResponse, error)
}

// PreauthAdapter 是面向国际卡收单通道的可选扩展接口，提供预授权请款与撤销能力。
// 调用方应通过 Registry.GetPreauth 发现，避免本地支付通道被迫实现无意义方法。
type PreauthAdapter interface {
	ChannelAdapter
	// CapturePayin 对已预授权冻结的代收订单执行全额或部分请款。
	CapturePayin(ctx context.Context, cred AccountCredentials, req CaptureRequest) (*PayinResponse, error)
	// VoidPayin 对未请款的预授权代收订单执行撤销解冻。
	VoidPayin(ctx context.Context, cred AccountCredentials, req VoidRequest) (*PayinResponse, error)
}

// ReconcileAdapter 是面向支持自动化对账通道的可选扩展接口，提供对账单拉取能力。
type ReconcileAdapter interface {
	ChannelAdapter
	// DownloadBill 按日拉取对账明细或获取对账文件临时下载链接。
	DownloadBill(ctx context.Context, cred AccountCredentials, req BillRequest) (*BillResponse, error)
}

// QuoteAdapter 是面向支持跨币种/USD 计价通道的可选扩展接口，提供实时汇率查询能力。
type QuoteAdapter interface {
	ChannelAdapter
	// QueryExchangeRate 查询上游渠道当前实时充值或提现参考汇率。
	QueryExchangeRate(ctx context.Context, cred AccountCredentials, req QuoteRequest) (*QuoteResponse, error)
}
