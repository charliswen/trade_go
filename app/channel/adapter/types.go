package adapter

import (
	"errors"
	"net/http"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/pkg/httpx"
)

// 通道抽象层统一哨兵错误，便于 channel-rpc 将适配器错误稳定映射为标准业务码。
var (
	// ErrNotSupported 表示当前上游通道未实现或不具备该能力（如本地通道不支持预授权）。
	ErrNotSupported = errors.New("adapter: capability not supported by channel")
	// ErrInvalidCredentials 表示通道子商户凭证（ConfigJSON）缺失关键字段或格式非法。
	ErrInvalidCredentials = errors.New("adapter: invalid channel credentials")
	// ErrInvalidRequest 表示请求入参违反基础契约约束（如空订单号、非正金额）。
	ErrInvalidRequest = errors.New("adapter: invalid request parameters")
	// ErrOrderNotFound 表示上游明确反馈目标订单不存在。
	ErrOrderNotFound = errors.New("adapter: order not found")
	// ErrWebhookIPDenied 表示回调来源 IP 未命中该通道账号配置的白名单网段。
	ErrWebhookIPDenied = errors.New("adapter: webhook source ip denied")
	// ErrWebhookSignInvalid 表示回调签名校验失败或报文结构损坏。
	ErrWebhookSignInvalid = errors.New("adapter: webhook signature invalid")
	// ErrWebhookReplay 表示回调时间戳超出允许的防重放时间窗。
	ErrWebhookReplay = errors.New("adapter: webhook timestamp expired or replayed")
	// ErrChannelDisabled 表示该自定义通道或子商户账号已被禁用/维护，拒绝发起新交易。
	ErrChannelDisabled = errors.New("adapter: channel or account disabled")
	// ErrAdapterNotFound 表示配置绑定的 adapter_code 未在注册表中注册。
	ErrAdapterNotFound = errors.New("adapter: adapter not registered")
)

// StandardStatus 将各上游渠道异构的返回码与状态统一映射为平台标准状态。
// 资金安全铁律：遇到网络超时、HTTP 5xx 或未映射的上游状态码时，必须返回 StatusUnknown，
// 严禁返回 StatusFinalFail，以防触发代付单误解冻或重复退回商户余额。
type StandardStatus string

const (
	StatusPending        StandardStatus = "PENDING"         // 上游已受理/处理中
	StatusRequiresAction StandardStatus = "REQUIRES_ACTION" // 待用户交互（3DS 挑战/收银台跳转/扫码）
	StatusAuthorized     StandardStatus = "AUTHORIZED"      // 国际卡预授权冻结成功（待请款或撤销）
	StatusSuccess        StandardStatus = "SUCCESS"         // 明确终态成功
	StatusPartialSuccess StandardStatus = "PARTIAL_SUCCESS" // 部分成功（部分收款或部分代付，需核对成功/失败金额）
	StatusOverpaid       StandardStatus = "OVERPAID"        // 超额收款终态（本地转账/VA 实付大于下单金额）
	StatusFinalFail      StandardStatus = "FINAL_FAIL"      // 明确终态失败（仅上游给出确定失败码时返回）
	StatusVoided         StandardStatus = "VOIDED"          // 预授权已撤销解冻（终态）
	StatusUnknown        StandardStatus = "UNKNOWN"         // 状态不明（超时/异常/未映射码，需后续查单核实）
)

// IsFinal 判断标准状态是否为业务终态。
func (s StandardStatus) IsFinal() bool {
	switch s {
	case StatusSuccess, StatusPartialSuccess, StatusOverpaid, StatusFinalFail, StatusVoided:
		return true
	default:
		return false
	}
}

// ErrorCategory 定义标准化错误归因类别，供智能路由降级、熔断与运维告警决策使用。
type ErrorCategory string

const (
	ErrCategoryUser    ErrorCategory = "USER"    // 付款人/收款人问题（余额不足、卡过期、账号无效），不应触发通道故障熔断
	ErrCategoryRisk    ErrorCategory = "RISK"    // 上游风控拒付或反洗钱拦截
	ErrCategoryChannel ErrorCategory = "CHANNEL" // 上游通道系统故障、限流或超时，计入熔断与切换候选
	ErrCategoryParam   ErrorCategory = "PARAM"   // 请求参数或币种/限额不符合上游规范
	ErrCategoryAuth    ErrorCategory = "AUTH"    // 密钥错误、签名不通过或 IP 白名单未配置
)

// ActionType 定义代收下单后前端或收银台需要执行的动作形态。
type ActionType string

const (
	ActionNone           ActionType = "NONE"            // 无需额外前端动作（如直连已完成或异步等待）
	ActionRedirectURL    ActionType = "REDIRECT_URL"    // 跳转至上游托管收银台页面
	ActionQRCode         ActionType = "QR_CODE"         // 展示二维码供用户扫码支付（如 PIX/PromptPay/QRIS）
	ActionVirtualAccount ActionType = "VIRTUAL_ACCOUNT" // 展示虚拟账户 VA 号码供用户网银转账
	ActionBankTransfer   ActionType = "BANK_TRANSFER"   // 展示收款银行卡/参考码供用户线下或网银转账
	ActionSDKToken       ActionType = "SDK_TOKEN"       // 前端嵌入组件 SDK 令牌（Component Mode）
	Action3DSChallenge   ActionType = "3DS_CHALLENGE"   // 国际卡 3DS 挑战验证页或 ACS 表单
	ActionFormSubmit     ActionType = "FORM_SUBMIT"     // 自动提交 HTML 表单跳转收银台（POST/GET）
)

// ReceiptContentType 定义代付回执单（水单/电子凭证）的内容承载形态，便于前端按类型直接渲染或下载。
type ReceiptContentType string

const (
	ReceiptTypeURL        ReceiptContentType = "URL"        // 外部链接或带过期时间的临时签名下载链接
	ReceiptTypeBase64     ReceiptContentType = "BASE64"     // Base64 编码的图像（PNG/JPG）或 PDF 文件内容
	ReceiptTypeHTML       ReceiptContentType = "HTML"       // 电子回执单 HTML 片段
	ReceiptTypeStructured ReceiptContentType = "STRUCTURED" // 结构化回执字段，由前端使用统一模板渲染
)

// VerifyStatus 定义上游 Webhook 异步回调的安全校验结果，与通道日志表 verify_status 字段保持一致。
type VerifyStatus int8

const (
	VerifyPassed         VerifyStatus = 1 // 1: 白名单、防重放与签名全部通过
	VerifyIPRejected     VerifyStatus = 2 // 2: 来源 IP 未命中白名单
	VerifySignFailed     VerifyStatus = 3 // 3: 签名校验或报文解析失败
	VerifyReplayRejected VerifyStatus = 4 // 4: 时间戳过期或重放拒绝
)

// BizType 定义上游回调或账单记录所属的业务域。
type BizType int8

const (
	BizPayin   BizType = 1 // 1: 代收
	BizPayout  BizType = 2 // 2: 代付
	BizRefund  BizType = 3 // 3: 退款
	BizDispute BizType = 4 // 4: 拒付/争议
)

// ChannelType 定义上游渠道的业务属性分类。
type ChannelType string

const (
	ChannelTypeCard      ChannelType = "CARD_ACQUIRER" // 国际卡收单行（Stripe/Adyen/Checkout 等）
	ChannelTypeLocal     ChannelType = "LOCAL_PSP"     // 海外本地支付聚合商（PIX/GCash/UPI/VA 等）
	ChannelTypeBank      ChannelType = "BANK_DIRECT"   // 银行直连通道
	ChannelTypeComposite ChannelType = "COMPOSITE_PSP" // 综合型跨境支付商（同时支持国际卡与多国本地支付）
	ChannelTypeSandbox   ChannelType = "SANDBOX"       // 平台内置联调与自动化测试沙盒通道
)

// IntegrationMode 定义收单交易的集成交互模式（与具体支付方式解耦）。
type IntegrationMode string

const (
	ModeHosted    IntegrationMode = "HOSTED"     // 托管收银台跳转模式（Checkout URL）
	ModeComponent IntegrationMode = "COMPONENT"  // 前置嵌入组件模式（ClientToken / JS SDK）
	ModeDirectAPI IntegrationMode = "DIRECT_API" // 纯服务端 API 直连模式（返回 QR/VA/卡直扣）
	ModeSDK       IntegrationMode = "SDK"        // 移动端原生 SDK 模式
)

// ChannelCapabilities 声明单个上游适配器支持的业务与扩展能力矩阵。
type ChannelCapabilities struct {
	SupportsPayin         bool // 是否支持代收下单与查单
	SupportsPayout        bool // 是否支持代付下发与查单
	SupportsPayoutCancel  bool // 是否支持代付取消订单
	SupportsPayoutReceipt bool // 是否支持获取代付回执单/水单
	SupportsRefund        bool // 是否支持代收退款与退款查询
	SupportsPreauth       bool // 是否支持预授权请款/撤销（实现 PreauthAdapter）
	SupportsPartialPayin  bool // 是否可能产生部分收款（少付）
	SupportsOverpaid      bool // 是否可能产生超额收款（超付）
	SupportsPartialPayout bool // 是否可能产生部分代付成功
	SupportsBalance       bool // 是否支持上游渠道账户余额查询
	SupportsReconcile     bool // 是否支持对账单下载（实现 ReconcileAdapter）
}

// ConfigFieldType 定义通道自声明配置项在管理后台表单中的输入控件类型。
type ConfigFieldType string

const (
	FieldTypeText     ConfigFieldType = "text"     // 单行文本
	FieldTypeTextarea ConfigFieldType = "textarea" // 多行文本（如 RSA 公私钥 PEM）
	FieldTypePassword ConfigFieldType = "password" // 密文输入框（如 API Key / Secret）
	FieldTypeBool     ConfigFieldType = "bool"     // 布尔开关
	FieldTypeInt      ConfigFieldType = "int"      // 整数输入
	FieldTypeJSON     ConfigFieldType = "json"     // JSON 对象（如多币种 AppID 映射）
)

// ConfigGroup 定义通道配置项所属的业务分组，用于在综合通道（同时支持代收与代付）中按勾选的业务类型分组展示与动态校验必填。
type ConfigGroup string

const (
	ConfigGroupCommon ConfigGroup = "common" // 通用配置（无论开代收还是代付均生效，默认分组）
	ConfigGroupPayin  ConfigGroup = "payin"  // 代收专属 API 配置（仅当该商户开通了代收方式时强制校验必填）
	ConfigGroupPayout ConfigGroup = "payout" // 代付专属 API 配置（仅当该商户开通了代付方式时强制校验必填）
)

// ConfigFieldSpec 描述单个上游通道在代码侧自声明的配置项规范（参考 trade 的 init_configs 模式并升级密钥分级与分组校验）。
// 管理后台据此动态渲染分组表单；后端保存时自动按勾选的业务分组校验 Required，并按 Secret 自动拆分至加密凭据列与普通扩展列。
type ConfigFieldSpec struct {
	Key          string          // 配置项唯一键（如 api_key / private_key / webhook_secret）
	Name         string          // 管理后台展示中文名（如 "商户RSA私钥"）
	FieldType    ConfigFieldType // 表单控件类型（默认 text）
	Group        ConfigGroup     // 所属业务分组（common / payin / payout，空默认视作 common）
	Required     bool            // 在所属分组激活时是否必填
	Secret       bool            // 是否为敏感密钥（true 自动加密存入 credentials_ciphertext，false 存入 extra_config）
	Display      bool            // 是否在后台表单展示（默认 true）
	DefaultValue string          // 可选默认值（字符串形式）
	Description  string          // 字段填写说明或示例
}

// TradeWaySpec 描述单个上游通道在代码侧自声明支持的业务类型与支付方式（参考 trade 的 init_trade_ways 模式）。
type TradeWaySpec struct {
	BizType             BizType  // 所属业务类型（BizPayin 代收 / BizPayout 代付）
	MethodCode          string   // 支付/代付方式编码（如 CARD / PIX / BANK_TRANSFER / H5_CLAIM）
	Name                string   // 后台展示名称
	DisplayName         string   // 收银台面向终端用户的展示名称（可选）
	RequiresClaimLink   bool     // 代付是否需要返回 H5 领取链接供收款人主动领取
	SupportedCountries  []string // 该方式支持的 ISO 两位国家码列表（["*"] 表示不限）
	SupportedCurrencies []string // 该方式支持的 ISO 三位币种码列表（["*"] 表示不限）
}

// ChannelMetadata 描述上游通道适配器的静态定义、配置项表单声明与能力矩阵，供管理后台和路由引擎自动发现。
type ChannelMetadata struct {
	Code                string              // 通道适配器唯一编码（小写，对应 t_channel.adapter_code）
	Name                string              // 通道展示名称
	ChannelType         ChannelType         // 通道类型分类
	Description         string              // 通道能力简介
	Capabilities        ChannelCapabilities // 支持的能力矩阵
	SupportedMethods    []string            // 支持的支付方式编码列表
	SupportedCurrencies []string            // 支持的 ISO 币种编码列表（"*" 表示不限）
	SupportedCountries  []string            // 支持的 ISO 两位国家码列表（"*" 表示不限）
	ConfigSchema        []ConfigFieldSpec   // 通道自声明的配置项清单（供后台渲染表单与保存校验）
	TradeWays           []TradeWaySpec      // 通道自声明的交易方式清单（区分代收/代付及领取链接特性）
}

// AccountCredentials 封装由 channel 服务自动查库并解密后的上游子商户（MID）凭证、代理与回调安全配置。
type AccountCredentials struct {
	ChannelCode        string         // 自定义通道编码（对应 t_channel.channel_code）
	AccountCode        string         // 自定义通道账户编码（对应 t_channel_account.account_code）
	MID                string         // 上游侧分配的商户号或业务 AppID
	Environment        string         // 运行环境（sandbox / production）
	APIBaseURL         string         // 上游 API 根地址（可覆盖适配器默认值）
	ConfigJSON         []byte         // 由 t_channel_account.credentials_ciphertext 解密后的敏感凭据 JSON
	ExtraConfig        map[string]any // 非敏感扩展配置（来自 t_channel_account.extra_config）
	CallbackURL        string         // 平台接收上游异步回调的公网地址
	CallbackToken      string         // 防猜测回调路径随机 Token（对应 t_channel.callback_token）
	ReturnURL          string         // 付款完成后的默认同步前端回跳地址
	CheckoutDomain     string         // 收银台域名（沙盒收银台与自建收银台拼接基准地址）
	WebhookIPWhitelist string         // 回调来源 IP/CIDR 白名单（逗号分隔，为空则不限制）
	EgressProxy        string         // 可选出站代理地址（支持 http/https/socks5）
	TimeoutMs          int64          // 单次上游请求超时阈值（毫秒，<=0 时采用适配器默认超时）
}

// TransportMeta 记录一次上游通信的传输审计元数据，直接对应通道日志表的审计字段。
// 安全红线：MaskedHeaders、MaskedRequest、MaskedResponse 必须已完成脱敏，严禁含明文密钥或敏感卡信息。
type TransportMeta struct {
	HTTPStatus     int    // 上游 HTTP 响应状态码（网络层失败时为 0）
	UpstreamMs     int64  // 上游通信耗时（T2 -> T3，毫秒）
	Endpoint       string // 实际请求路径或逻辑动作标识
	MaskedHeaders  string // 已脱敏的请求头 JSON
	MaskedRequest  string // 已脱敏的请求报文（大字段需截断）
	MaskedResponse string // 已脱敏的响应报文（大体积回执 Base64 需截断摘要）
}

// TransportMetaFromHTTP 将 pkg/httpx.Response 转换为通道标准审计元信息 TransportMeta。
func TransportMetaFromHTTP(res *httpx.Response, endpoint string) TransportMeta {
	if res == nil {
		return TransportMeta{Endpoint: endpoint}
	}
	ep := endpoint
	if ep == "" {
		ep = res.Endpoint
	}
	return TransportMeta{
		HTTPStatus:     res.StatusCode,
		UpstreamMs:     res.DurationMs,
		Endpoint:       ep,
		MaskedHeaders:  res.MaskedHeaders,
		MaskedRequest:  res.MaskedRequest,
		MaskedResponse: res.MaskedResponse,
	}
}

// NormalizedError 将上游异构错误码映射为平台统一的错误归因模型。
type NormalizedError struct {
	StdCode       string        // 平台标准错误码（如 INSUFFICIENT_FUNDS / UPSTREAM_TIMEOUT）
	Category      ErrorCategory // 错误归因类别（USER / RISK / CHANNEL / PARAM / AUTH）
	IsFinalFail   bool          // 是否明确终态失败（false 表示不可判定失败，严禁退回代付资金）
	AllowFailover bool          // 是否允许路由引擎自动切换至备选通道重试（仅代收下单前可重试错误为 true）
	RawCode       string        // 上游原始返回码
	RawMessage    string        // 上游原始错误文案
}

// AddressInfo 表示国际收单账单地址或跨境代付收款人地址（如美国 ACH 必填）。
type AddressInfo struct {
	Country    string // 两位 ISO 国家码（大写）
	State      string // 省/州
	City       string // 城市
	Street1    string // 详细街道地址行 1
	Street2    string // 详细街道地址行 2（可选）
	PostalCode string // 邮政编码
}

// PayerInfo 表示代收交易的付款人信息，兼顾国际卡 3DS 风控与拉美/东南亚本地支付实名校验。
type PayerInfo struct {
	UserID         string       // 商户侧终端用户唯一 ID（原始 member_id，冗余审计）
	PlatformUserNo string       // 平台统一格式用户编号（EU 前缀，优先作为上传上游的商户用户号）
	UpstreamUserID string       // 已缓存的上游用户/客户编号（复用时免重复建档）
	FirstName      string       // 名
	LastName       string       // 姓
	FullName       string       // 完整姓名
	Email          string       // 邮箱
	Phone          string       // 手机号
	Birthday       string       // 出生日期（YYYY-MM-DD）
	DocumentType   string       // 证件类型（如 CPF / CNPJ / CURP / NATIONAL_ID）
	DocumentNo     string       // 证件号码
	BillingAddress *AddressInfo // 账单地址（国际卡 AVS/3DS 常用）
}

// CardInput 表示直连卡收单或 MIT 复购的卡要素（仅内存透传，严禁落库或写入日志）。
type CardInput struct {
	Number       string // 卡号（仅直连收单时瞬时透传，绝不可明文落库）
	ExpiryMonth  string // 有效期月（MM）
	ExpiryYear   string // 有效期年（YYYY）
	CVV          string // 安全码（绝不可落库或留痕）
	HolderName   string // 持卡人姓名
	PaymentToken string // 令牌化卡凭证（如 MIT 场景的 tokenID）
}

// GoodsItem 描述交易商品明细（中东本地支付、风控审计及收银台展示常用）。
type GoodsItem struct {
	SKU       string          // 商品唯一标识
	Name      string          // 商品名称
	Quantity  int32           // 商品数量
	UnitPrice decimal.Decimal // 商品单价
	ImageURL  string          // 商品图片地址
}

// BankTransferInfo 描述本地银行转账/虚拟账户（VA）/参考码类代收的收款指引信息。
type BankTransferInfo struct {
	BankCode      string     // 收款银行编码
	BankName      string     // 收款银行名称
	AccountNo     string     // 收款账号或虚拟账户 VA 号码
	AccountName   string     // 收款户名
	ReferenceCode string     // 付款参考码（如埃及 Fawry/参考码、巴西 Boleto 条码）
	Remark        string     // 要求用户填写的转账附言/备注
	ExpiresAt     *time.Time // 转账指引失效时间
}

// CheckoutAction 统一承载代收下单后的收银台或前端引导动作，支持多种交互形态解耦共存。
type CheckoutAction struct {
	Type          ActionType        // 主推荐动作类型
	RedirectURL   string            // 托管收银台跳转链接（Checkout Mode）
	ClientToken   string            // 前置组件嵌入令牌（Component Mode，可与 RedirectURL 同时返回）
	QRCode        string            // 二维码内容（文本串或二维码链接）
	DeepLink      string            // 移动端钱包拉起 DeepLink
	FormMethod    string            // 自动表单提交方式（GET / POST，ActionFormSubmit 时有效）
	FormFields    map[string]string // 自动提交表单隐藏字段键值对（ActionFormSubmit 时有效）
	BankTransfer  *BankTransferInfo // 虚拟账户 VA / 银行转账 / 参考码指引信息
	ThreeDSParams map[string]any    // 3DS 挑战验证参数（如 ACS URL / CReq / Method URL）
	ExpiresAt     *time.Time        // 收银台或支付凭证有效期
	Params        map[string]any    // 其他渠道扩展前端参数
}

// PayinRequest 统一下单代收请求参数。
type PayinRequest struct {
	OrderNo         string          // 平台代收订单号（PI 开头）
	MethodCode      string          // 指定单一支付方式编码（如 CARD / PIX / GCASH / VA）
	PaymentMethods  []string        // 聚合收银台允许展示的支付方式有序列表（与 MethodCode 互斥或补充）
	IntegrationMode IntegrationMode // 集成模式（HOSTED / COMPONENT / DIRECT_API / SDK）
	CountryCode     string          // 两位 ISO 国家码（大写）
	Currency        string          // 订单币种（三位 ISO 大写，如 USD / BRL；通道仅处理自身支持的原币种）
	MinorUnit       int32           // 币种最小精度位数（如 USD=2，JPY=0）
	Amount          decimal.Decimal // 交易金额（主币种单位，严禁使用 float64）
	Preauth         bool            // 是否发起预授权冻结（仅支持预授权的国际卡通道有效）
	Subject         string          // 交易标题/商品概要
	Description     string          // 交易备注详情
	ClientIP        string          // 付款人客户端 IP
	UserAgent       string          // 付款人浏览器 User-Agent（国际卡 3DS 风控所需）
	ReturnURL       string          // 支付成功后的同步回跳地址
	FailReturnURL   string          // 支付失败后的同步回跳地址（可选）
	CancelReturnURL string          // 用户主动取消支付的回跳地址（可选）
	NotifyURL       string          // 异步回调通知地址
	ExpireSeconds   int64           // 订单支付有效期（秒，<=0 时采用通道默认）
	Payer           *PayerInfo      // 付款人信息
	Card            *CardInput      // 直连卡或 MIT 令牌信息（可选）
	Goods           []GoodsItem     // 商品明细（可选）
	Extra           map[string]any  // 渠道差异化扩展字段（含沙盒场景触发参数）
}

// CardMeta 描述国际卡交易返回或回调携带的 PCI DSS 合规脱敏卡扩展元数据（严禁包含明文 PAN / CVV）。
type CardMeta struct {
	CardScheme        string // 卡组织（VISA/MASTERCARD/AMEX/JCB/UNIONPAY）
	CardType          string // 卡种（CREDIT/DEBIT/PREPAID）
	CardBin           string // 卡 BIN（严格截断为前 6 位，PCI Req 3.5.1）
	CardLast4         string // 卡号末 4 位
	CardFingerprint   string // 合规卡片指纹（PSP/卡组织返回）
	NetworkToken      string // 卡组织网络令牌（如有）
	CardExpMonth      string // 有效期月（MM）
	CardExpYear       string // 有效期年（YYYY）
	CardHolderName    string // 持卡人姓名
	IssuerCountry     string // 发卡行国家码（ISO-2）
	IsCommercial      bool   // 是否商务卡
	BillingDescriptor string // 实际账单描述符
	AuthCode          string // 发卡行授权码
	ARN               string // Acquirer Reference Number
	RRN               string // Retrieval Reference Number
	ThreeDSVersion    string // 3DS 版本（如 2.1.0 / 2.2.0）
	ThreeDSStatus     int32  // 3DS 状态（0:未启用 1:无感通过 2:Challenge中 3:Challenge通过 4:失败 5:豁免）
	ECI               string // ECI 值（如 05/02/06）
	CAVV              string // 3DS 认证密文（CAVV/AAV）
	DSTransID         string // 目录服务器交易 ID
	ACSTransID        string // ACS 交易 ID
}

// PayinResponse 统一下单、查单、请款或撤销的代收响应结果。
type PayinResponse struct {
	ChannelOrderNo string           // 上游渠道返回的交易单号
	Status         StandardStatus   // 映射后的标准状态
	Amount         decimal.Decimal  // 订单下单金额
	ActualAmount   decimal.Decimal  // 实际到账/实收金额（用于校验部分收款或超额收款）
	FeeAmount      decimal.Decimal  // 上游通道手续费（若返回）
	Currency       string           // 订单币种
	Checkout       *CheckoutAction  // 收银台动作与前端指引信息
	CardMasked     string           // 脱敏卡号（前六后四或后四位，卡交易可选返回）
	CardMeta       *CardMeta        // PCI 合规卡扩展元数据（3DS / 6+4 / ARN / RRN / AuthCode）
	PaymentToken   string           // 支付令牌（MIT 复购场景可选返回）
	UpstreamUserID string           // 上游返回的客户/用户编号（用于持久化至 t_channel_user_binding 供同用户复用）
	Is3DS          *bool            // 是否触发 3DS（卡交易可选返回）
	PaidAt         *time.Time       // 支付成功时间（UTC）
	Error          *NormalizedError // 标准化错误信息（成功时可为空）
	Transport      TransportMeta    // 已脱敏的传输与耗时审计元信息
}

// QueryPayinRequest 统一代收主动查单请求参数。
type QueryPayinRequest struct {
	OrderNo        string         // 平台代收订单号
	ChannelOrderNo string         // 上游渠道订单号（如有）
	Currency       string         // 订单币种（部分通道如 HaiPay 按币种路由接口路径与 AppID）
	Extra          map[string]any // 渠道扩展参数
}

// CaptureRequest 统一预授权请款请求参数。
type CaptureRequest struct {
	OrderNo        string          // 原平台代收订单号
	ChannelOrderNo string          // 原上游渠道订单号
	CaptureNo      string          // 本次请款幂等单号
	Currency       string          // 币种
	MinorUnit      int32           // 最小精度位数
	Amount         decimal.Decimal // 请款金额（<=0 或等于原金额表示全额请款）
	Extra          map[string]any  // 渠道扩展参数
}

// VoidRequest 统一预授权撤销请求参数。
type VoidRequest struct {
	OrderNo        string         // 原平台代收订单号
	ChannelOrderNo string         // 原上游渠道订单号
	Reason         string         // 撤销原因
	Extra          map[string]any // 渠道扩展参数
}

// RefundRequest 统一发起代收退款请求参数。
type RefundRequest struct {
	RefundNo       string          // 平台退款单号（RF 开头，幂等键）
	OrderNo        string          // 原平台代收单号
	ChannelOrderNo string          // 原上游渠道单号
	Currency       string          // 退款币种
	MinorUnit      int32           // 币种最小精度位数
	Amount         decimal.Decimal // 退款金额（正数）
	Reason         string          // 退款原因
	NotifyURL      string          // 退款异步通知地址（可选）
	Extra          map[string]any  // 渠道扩展参数
}

// QueryRefundRequest 统一退款查询请求参数（部分通道退款申请非终态，需以查单或回调为准）。
type QueryRefundRequest struct {
	RefundNo        string         // 平台退款单号
	ChannelRefundNo string         // 上游退款单号（如有）
	OrderNo         string         // 原平台代收单号
	ChannelOrderNo  string         // 原上游代收单号
	Currency        string         // 退款币种
	Extra           map[string]any // 渠道扩展参数
}

// RefundResponse 统一代收退款申请与查询响应结果。
type RefundResponse struct {
	ChannelRefundNo  string           // 上游退款单号
	Status           StandardStatus   // 映射后的标准状态
	RefundAmount     decimal.Decimal  // 实际退款金额
	FeeAmount        decimal.Decimal  // 退款手续费（如有）
	Currency         string           // 退款币种
	PaymentReference string           // 上游/银行退款参考号（如印度 UTR）
	RefundedAt       *time.Time       // 退款完成时间（UTC）
	Error            *NormalizedError // 标准化错误信息
	Transport        TransportMeta    // 传输审计元信息
}

// BeneficiaryInfo 统一描述代付收款人账户信息，覆盖银行卡、电子钱包、PIX、UPI/IFSC、ACH 等多地区要求。
type BeneficiaryInfo struct {
	UserID         string       // 商户侧收款用户唯一 ID（原始 member_id 或老商户账号兜底号）
	PlatformUserNo string       // 平台统一格式用户编号（EU 前缀，优先作为上传上游的 payee_id）
	UpstreamUserID string       // 已缓存的上游受益人/用户编号（如 PayPlus beneficiary_id，复用时跳过建档请求）
	AccountType    string       // 账户类型（如 BANK_ACCOUNT / EWALLET）
	BankCode       string       // 收款银行编码或钱包编码（如 PIX / PayPal / 银行代码）
	BankName       string       // 收款银行名称
	BranchCode     string       // 支行代码（可选）
	BranchName     string       // 支行名称（可选）
	AccountNo      string       // 收款账号/银行卡号/钱包号/PIX Key/IBAN
	AccountName    string       // 收款人姓名
	FirstName      string       // 收款人名（已规范化，可选）
	LastName       string       // 收款人姓（已规范化，可选）
	IdentifyType   string       // 账号/证件标识类型（如 CPF/CNPJ/PHONE/EMAIL/TURKISH_ID/ROUTING）
	IdentifyNo     string       // 收款人证件号（可选）
	IFSC           string       // 印度 IFSC 编码（可选）
	SWIFT          string       // 国际电汇 SWIFT/BIC 编码（可选）
	RoutingCode    string       // 美国 ACH Routing Number / 英国 Sort Code 等（可选）
	Phone          string       // 收款人手机号
	Email          string       // 收款人邮箱
	Birthday       string       // 收款人出生日期（YYYY-MM-DD）
	Address        *AddressInfo // 收款人地址（如美国 ACH 必填）
}

// PayoutRequest 统一发起代付（出款）请求参数。
type PayoutRequest struct {
	OrderNo     string          // 平台代付订单号（PO 开头）
	MethodCode  string          // 代付方式编码（如 BANK_TRANSFER / PIX / EWALLET）
	CountryCode string          // 两位 ISO 国家码（大写）
	Currency    string          // 三位 ISO 币种码（大写）
	MinorUnit   int32           // 币种最小精度位数
	Amount      decimal.Decimal // 代付金额（主币种单位）
	Purpose     string          // 出款用途/备注（部分跨境通道合规必填）
	Subject     string          // 出款标题
	NotifyURL   string          // 异步回调地址
	Beneficiary BeneficiaryInfo // 收款人账户与实名要素
	Extra       map[string]any  // 渠道差异化扩展字段（含沙盒场景触发参数）
}

// PayoutResponse 统一发起或查询代付响应结果。
type PayoutResponse struct {
	ChannelOrderNo  string           // 上游代付单号
	Status          StandardStatus   // 映射后的标准状态
	Amount          decimal.Decimal  // 订单总金额
	SuccessAmount   decimal.Decimal  // 已成功出款金额（成功或部分成功场景）
	FailedAmount    decimal.Decimal  // 明确失败金额（部分成功或失败场景）
	FeeAmount       decimal.Decimal  // 上游代付手续费（如有）
	Currency        string           // 代付币种
	BankReferenceNo string           // 银行出款参考号/水单号/UTR/交易 Hash
	ClaimURL        string           // H5 领取链接（如 PayPlus Apple Cash 等领取型代付返回）
	ClaimToken      string           // H5 领取会话令牌（用于后续查单与商户确认关联）
	Unclaimed       bool             // 是否处于“待收款人主动领取”状态
	Cancelable      bool             // 上游指示当前订单是否允许调用 CancelPayout 撤销
	UpstreamUserID  string           // 上游返回或复用的受益人/用户编号（如 PayPlus beneficiary_id）
	PaidAt          *time.Time       // 出款完成时间（UTC）
	Error           *NormalizedError // 标准化错误信息
	Transport       TransportMeta    // 传输审计元信息
}

// QueryPayoutRequest 统一代付主动查单请求参数。
type QueryPayoutRequest struct {
	OrderNo        string         // 平台代付订单号
	ChannelOrderNo string         // 上游代付订单号（如有）
	Currency       string         // 代付币种
	Extra          map[string]any // 渠道扩展参数
}

// CancelPayoutRequest 统一代付取消订单请求参数。
type CancelPayoutRequest struct {
	OrderNo        string         // 平台代付订单号
	ChannelOrderNo string         // 上游代付订单号（如有）
	Currency       string         // 代付币种
	Reason         string         // 取消原因
	Extra          map[string]any // 渠道扩展参数
}

// CancelPayoutResponse 统一代付取消订单响应结果。
// 资金安全铁律：仅当上游明确确认订单已撤销且未出款时才允许返回 Cancelled=true 且 Status=StatusFinalFail；
// 遇到超时、HTTP 5xx 或状态不明时必须返回 Cancelled=false 且 Status=StatusUnknown，严禁误退商户余额。
type CancelPayoutResponse struct {
	ChannelOrderNo string           // 上游代付单号
	Status         StandardStatus   // 取消操作后的订单标准状态
	Cancelled      bool             // 上游是否明确确认已取消成功
	Error          *NormalizedError // 标准化错误信息
	Transport      TransportMeta    // 传输审计元信息
}

// PayoutReceiptRequest 统一获取代付回执单（水单/电子凭证）请求参数。
type PayoutReceiptRequest struct {
	OrderNo         string         // 平台代付订单号
	ChannelOrderNo  string         // 上游代付订单号（如有）
	Currency        string         // 代付币种
	Format          string         // 期望回执形态提示（可选：URL / BASE64 / IMAGE / PDF / HTML / STRUCTURED）
	Lang            string         // 期望回执语言（可选：zh / en）
	ShowFee         bool           // 是否在回执上展示手续费（部分通道如 HaiPay PDF 支持）
	ShowRemark      bool           // 是否在回执上展示备注
	UseActualAmount bool           // 是否使用实际到账金额渲染
	Extra           map[string]any // 渠道扩展参数
}

// PayoutReceiptResponse 统一代付回执单响应结果，兼容外链、图像/PDF Base64、HTML 与结构化字段四类前端展示形态。
type PayoutReceiptResponse struct {
	ChannelOrderNo  string             // 上游代付单号
	BankReferenceNo string             // 银行水单号/UTR/参考编号
	ReceiptType     ReceiptContentType // 回执内容形态（URL / BASE64 / HTML / STRUCTURED）
	ContentType     string             // MIME 类型（如 image/png / image/jpeg / application/pdf / text/html）
	FileName        string             // 建议下载文件名（如 receipt_PO2612020001.png）
	ReceiptURL      string             // 回执外链或临时下载链接（ReceiptType=URL 时有效）
	URLExpiresAt    *time.Time         // 外链过期时间（UTC，可选）
	ContentBase64   string             // 纯 Base64 载荷（不含 data: 前缀，ReceiptType=BASE64 时有效）
	HTMLContent     string             // 电子回执 HTML 内容（ReceiptType=HTML 时有效）
	StructuredData  map[string]any     // 结构化回执明细（收付款人、银行、金额、UTR、时间等，便于前端兜底渲染）
	IssuedAt        *time.Time         // 回执签发时间（UTC）
	Error           *NormalizedError   // 标准化错误信息
	Transport       TransportMeta      // 传输审计元信息（超大 Base64 自动摘要截断）
}

// CallbackRequest 封装上游 Webhook 回调的完整原始请求上下文，交由适配器进行 IP/防重放/验签与标准化解析。
type CallbackRequest struct {
	BizType       BizType           // 预期业务类型（0 表示由适配器从报文自动识别）
	SourceIP      string            // 回调请求来源客户端 IP
	CallbackToken string            // 边缘 webhook 路径中携带的防猜测随机 Token（非空时框架层统一校验）
	Headers       http.Header       // 原始 HTTP 请求头
	Query         map[string]string // 原始 URL Query 参数
	RawBody       []byte            // 原始 HTTP 请求体字节（验签必须基于原始报文）
}

// CallbackResult 统一的上游 Webhook 验签与解析结果。
type CallbackResult struct {
	VerifyStatus     VerifyStatus    // 安全校验结果（1通过 / 2IP拒 / 3验签败 / 4重放拒）
	BizType          BizType         // 识别出的业务类型（代收/代付/退款/拒付）
	IsConfirm        bool            // 是否为上游打款前发起的“商户二次确认回调”（如 PayPlus PAYOUT.ORDER.CREATE_CONFIRM）
	EventType        string          // 上游原始事件类型（如 payin.succeeded / payout.failed）
	OrderNo          string          // 平台订单号（退款场景为原单号或退款单号，按业务域约定）
	RefundNo         string          // 平台退款单号（BizType=BizRefund 时填充）
	ChannelOrderNo   string          // 上游渠道订单号
	ChannelRefundNo  string          // 上游退款单号（BizType=BizRefund 时填充）
	ClaimToken       string          // H5 领取型代付确认/回调关联令牌（如 PayPlus reference_id/h5Token）
	Status           StandardStatus  // 映射后的标准状态
	Amount           decimal.Decimal // 订单金额
	ActualAmount     decimal.Decimal // 实际到账/实付金额（少付/超付场景与 Amount 不同）
	SuccessAmount    decimal.Decimal // 实际成功金额
	FailedAmount     decimal.Decimal // 明确失败金额（部分成功场景）
	FeeAmount        decimal.Decimal // 通道手续费
	Currency         string          // 币种
	BankReferenceNo  string          // 银行参考号 / UTR / 交易 Hash
	CardMasked       string          // 脱敏卡号（卡交易可选）
	CardMeta         *CardMeta       // PCI 合规卡扩展元数据（可选）
	PaymentToken     string          // MIT 支付令牌（卡交易可选）
	Is3DS            *bool           // 是否触发 3DS（卡交易可选）
	PaidAt           *time.Time      // 上游完成时间（UTC）
	AckHTTPStatus    int             // 要求网关返回给上游的 HTTP 状态码（默认 200）
	AckBody          string          // 上游要求的回执响应体（例如 "SUCCESS" / "ok"）
	AckContentType   string          // 回执响应的 Content-Type
	RawCode          string          // 上游原始状态码
	RawMessage       string          // 上游原始失败原因或提示
	MaskedRawPayload string          // 已脱敏的回调原始报文
	ChannelCode      string          // 由 Dispatcher 解析填充的实际通道编码（支持 /webhook/{token} 反查留痕）
	AccountCode      string          // 由 Dispatcher 解析填充的实际子商户编码
}

// BalanceRequest 统一查询上游渠道账户余额请求参数。
type BalanceRequest struct {
	Currency string         // 目标币种（ISO 三位大写）
	Extra    map[string]any // 渠道扩展参数（如多账户类型指定）
}

// BalanceResponse 统一的上游渠道账户四维余额查询结果（对齐主流跨境 PSP 账务模型）。
type BalanceResponse struct {
	Currency  string          // 币种
	Total     decimal.Decimal // 账户总余额
	Available decimal.Decimal // 可用余额（可直接发起代付）
	Frozen    decimal.Decimal // 冻结余额（代付在途或风控冻结）
	Unsettled decimal.Decimal // 待入账/未结算余额（T+N 在途资金）
	UpdatedAt *time.Time      // 余额快照时间（UTC）
	Transport TransportMeta   // 传输审计元信息
}

// BillRequest 统一对账单拉取请求参数（面向实现 ReconcileAdapter 的通道）。
type BillRequest struct {
	BillDate string         // 对账日期（YYYY-MM-DD）
	BizType  BizType        // 对账业务类型（0 表示综合账单，1 代收，2 代付，3 退款）
	Currency string         // 币种（可选）
	Extra    map[string]any // 渠道扩展参数
}

// BillItem 表示标准化后的单条对账明细。
type BillItem struct {
	BizType         BizType         // 业务类型
	OrderNo         string          // 平台订单号
	ChannelOrderNo  string          // 上游渠道订单号
	Status          StandardStatus  // 账单内交易状态
	Currency        string          // 币种
	Amount          decimal.Decimal // 交易金额
	FeeAmount       decimal.Decimal // 通道手续费
	SettledAmount   decimal.Decimal // 实际清算金额
	BankReferenceNo string          // 银行参考号/UTR
	TradedAt        time.Time       // 交易完成时间（UTC）
}

// BillResponse 统一对账单拉取响应，同时兼容直接返回明细数组与返回临时文件下载链接两种上游形态。
type BillResponse struct {
	BillDate      string        // 对账日期
	Currency      string        // 币种
	Items         []BillItem    // 已解析的标准对账明细（支持直接拉取的通道填充）
	FileURL       string        // 对账文件临时下载地址（如 HaiPay /common/document/download 返回）
	FileExpiresAt *time.Time    // 对账文件链接过期时间（UTC）
	Transport     TransportMeta // 传输审计元信息
}
