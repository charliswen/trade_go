// Package payplus 实现上游跨境支付通道 PayPlus 的完整标准适配器（adapter_code = "payplus"）：
//   - 代收（Payin）：支持 US/GB/EU/AU 多币种（Apple Pay / PayPal / 信用卡 / Google Pay / Cash App），
//     采用每笔独立会话密钥的 AES-256-GCM + RSA-OAEP-SHA512 混合加密信封协议；
//   - 代付（Payout）：支持 PayPal / ACH 银行转账 / 银行卡 / Cash App 直付及 Apple Pay H5 领取链接代付，
//     采用平铺/H5 字典序 SHA-256 签名、受益人自动建档反查、双接口查单核实与商户二次确认回调（PAYOUT.ORDER.CREATE_CONFIRM）。
package payplus

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/charliswen/trade_go/app/channel/adapter"
)

// AdapterCode 为 PayPlus 适配器在注册表与 t_channel.adapter_code 中的固定标识。
const AdapterCode = "payplus"

// PayPlus 默认沙盒与生产网关域名（当 t_channel.api_base_url 为空时兜底使用）。
const (
	DefaultPayinSandboxURL  = "https://pay-sandbox.payplus.net"
	DefaultPayoutSandboxURL = "https://sandbox-api.payplus.net"
)

// Config 封装 PayPlus 通道子商户（MID）的完整运行时配置（自动合并解密后的 ConfigJSON 与非敏感 ExtraConfig）。
// 按 PayPlus 官方双系统结构分为「代收 API 组（payin）」与「代付 API 组（payout）」：
//   - 若仅开通代收方式，只需填写 payin 组；
//   - 若仅开通代付方式，只需填写 payout 组；
//   - 若同一商户同时开通代收与代付，在一页内分别填完两组即可（若两边 AppId/Key 相同亦兼容回落复用）。
type Config struct {
	PayinBaseURL  string `json:"payin_base_url"`  // 可选：代收网关地址（留空复用 t_channel.api_base_url）
	AppID         string `json:"app_id"`          // 代收 x-app-id（若未单独配 payout_app_id 亦作代付兜底）
	APIKey        string `json:"api_key"`         // 代收 x-Api-Key（若未单独配 payout_api_key 亦作代付兜底）
	ClientID      string `json:"client_id"`       // 代收 x-client-id（开通代收时必填）
	PublicKey     string `json:"public_key"`      // PayPlus 上游 RSA-2048 公钥（PEM 或裸 Base64 DER，开通代收时必填）
	SecretKey     string `json:"secret_key"`      // 兼容旧配置字段名（等同 public_key）
	Domain        string `json:"domain"`          // 报备商品站点域名（sku_url）
	PayoutBaseURL string `json:"payout_base_url"` // 可选：代付网关地址（留空复用 t_channel.api_base_url）
	PayoutAppID   string `json:"payout_app_id"`   // 代付 AppId（开通代付时必填，与代收相同时可直接填同值）
	PayoutAPIKey  string `json:"payout_api_key"`  // 代付签名密钥 AppKey（开通代付时必填）
}

// ParseConfig 从 AccountCredentials 解析并合并 PayPlus 敏感凭据与扩展配置。
func ParseConfig(cred adapter.AccountCredentials) (Config, error) {
	var cfg Config
	if len(cred.ConfigJSON) > 0 {
		if err := json.Unmarshal(cred.ConfigJSON, &cfg); err != nil {
			return cfg, fmt.Errorf("%w: decode payplus credentials json: %v", adapter.ErrInvalidCredentials, err)
		}
	}
	// 合并非敏感 ExtraConfig（ConfigJSON 中未覆盖的字段从 ExtraConfig 读取）
	if len(cred.ExtraConfig) > 0 {
		if cfg.PayinBaseURL == "" {
			cfg.PayinBaseURL = strFromAny(cred.ExtraConfig["payin_base_url"])
		}
		if cfg.AppID == "" {
			cfg.AppID = strFromAny(cred.ExtraConfig["app_id"])
		}
		if cfg.ClientID == "" {
			cfg.ClientID = strFromAny(cred.ExtraConfig["client_id"])
		}
		if cfg.Domain == "" {
			cfg.Domain = strFromAny(cred.ExtraConfig["domain"])
		}
		if cfg.PayoutBaseURL == "" {
			cfg.PayoutBaseURL = strFromAny(cred.ExtraConfig["payout_base_url"])
		}
		if cfg.PayoutAppID == "" {
			cfg.PayoutAppID = strFromAny(cred.ExtraConfig["payout_app_id"])
		}
	}

	cfg.PayinBaseURL = strings.TrimSpace(cfg.PayinBaseURL)
	cfg.AppID = strings.TrimSpace(cfg.AppID)
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	cfg.ClientID = strings.TrimSpace(cfg.ClientID)
	cfg.PublicKey = strings.TrimSpace(cfg.PublicKey)
	if cfg.PublicKey == "" {
		cfg.PublicKey = strings.TrimSpace(cfg.SecretKey)
	}
	cfg.Domain = strings.TrimSpace(cfg.Domain)
	cfg.PayoutBaseURL = strings.TrimSpace(cfg.PayoutBaseURL)
	cfg.PayoutAppID = strings.TrimSpace(cfg.PayoutAppID)
	cfg.PayoutAPIKey = strings.TrimSpace(cfg.PayoutAPIKey)

	return cfg, nil
}

// effectivePayoutAppID 返回代付实际使用的 AppId（优先 payout_app_id，否则回落 app_id）。
func (c Config) effectivePayoutAppID() string {
	if c.PayoutAppID != "" {
		return c.PayoutAppID
	}
	return c.AppID
}

// effectivePayoutAPIKey 返回代付实际使用的 SHA-256 签名密钥（优先 payout_api_key，否则回落 api_key）。
func (c Config) effectivePayoutAPIKey() string {
	if c.PayoutAPIKey != "" {
		return c.PayoutAPIKey
	}
	return c.APIKey
}

// effectivePayinBaseURL 解析代收接口基础域名（优先 payin_base_url，其次通道 api_base_url，最后兜底沙盒）。
func (c Config) effectivePayinBaseURL(cred adapter.AccountCredentials) string {
	if u := strings.TrimRight(c.PayinBaseURL, "/"); u != "" {
		return u
	}
	if u := strings.TrimRight(strings.TrimSpace(cred.APIBaseURL), "/"); u != "" {
		return u
	}
	return DefaultPayinSandboxURL
}

// effectivePayoutBaseURL 解析代付接口基础域名（支持单账号同时做代收/代付时独立配置代付网关）。
func (c Config) effectivePayoutBaseURL(cred adapter.AccountCredentials) string {
	if u := strings.TrimRight(c.PayoutBaseURL, "/"); u != "" {
		return u
	}
	if u := strings.TrimRight(strings.TrimSpace(cred.APIBaseURL), "/"); u != "" {
		return u
	}
	return DefaultPayoutSandboxURL
}

// payinMethodCode 将平台标准支付方式码映射为 PayPlus 代收整型 payment_method 枚举。
func payinMethodCode(methodCode string) (int, error) {
	switch strings.ToUpper(strings.TrimSpace(methodCode)) {
	case "APPLE_PAY", "APPLE", "US_APPLE":
		return 1, nil
	case "PAYPAL", "US_PAYPAL":
		return 2, nil
	case "CREDIT_CARD", "CARD", "US_CREDIT":
		return 3, nil
	case "GOOGLE_PAY", "GOOGLE", "US_GOOGLE":
		return 5, nil
	case "CASH_APP", "CASHAPP", "US_CASH":
		return 8, nil
	default:
		return 0, fmt.Errorf("%w: unsupported payplus payin method_code %q", adapter.ErrInvalidRequest, methodCode)
	}
}

// areaCodeByCountry 按国家码返回默认国际电话区号。
func areaCodeByCountry(country string) string {
	switch strings.ToUpper(strings.TrimSpace(country)) {
	case "GB", "UK":
		return "44"
	case "AU":
		return "61"
	case "DE":
		return "49"
	case "FR":
		return "33"
	case "ES":
		return "34"
	case "IT":
		return "39"
	case "NL":
		return "31"
	default:
		return "1"
	}
}

func strFromAny(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(fmt.Sprintf("%v", v))
}

func configSchema() []adapter.ConfigFieldSpec {
	return []adapter.ConfigFieldSpec{
		// 代收 API 配置区（仅当该商户勾选开放了代收方式时强制必填）
		{Key: "payin_base_url", Name: "代收网关地址", FieldType: adapter.FieldTypeText, Group: adapter.ConfigGroupPayin, Required: false, Secret: false, Display: true, Description: "可选：PayPlus 代收 API 根地址（如 https://pay-sandbox.payplus.net，留空复用通道 api_base_url）"},
		{Key: "app_id", Name: "代收 App ID", FieldType: adapter.FieldTypeText, Group: adapter.ConfigGroupPayin, Required: true, Secret: false, Display: true, Description: "PayPlus 代收请求头 x-app-id"},
		{Key: "api_key", Name: "代收 API Key", FieldType: adapter.FieldTypePassword, Group: adapter.ConfigGroupPayin, Required: true, Secret: true, Display: false, Description: "PayPlus 代收请求头 x-Api-Key"},
		{Key: "client_id", Name: "代收 Client ID", FieldType: adapter.FieldTypeText, Group: adapter.ConfigGroupPayin, Required: true, Secret: false, Display: true, Description: "PayPlus 代收请求头 x-client-id"},
		{Key: "public_key", Name: "上游 RSA 公钥", FieldType: adapter.FieldTypeTextarea, Group: adapter.ConfigGroupPayin, Required: true, Secret: true, Display: false, Description: "PayPlus 上游 RSA-2048 公钥（PEM 或裸 Base64 DER，用于 RSA-OAEP-SHA512 加密会话密钥）"},
		{Key: "domain", Name: "报备商品域名", FieldType: adapter.FieldTypeText, Group: adapter.ConfigGroupPayin, Required: false, Secret: false, Display: true, Description: "PayPlus 代收 goods_infos.sku_url 报备站点域名"},
		// 代付 API 配置区（仅当该商户勾选开放了代付方式时强制必填）
		{Key: "payout_base_url", Name: "代付网关地址", FieldType: adapter.FieldTypeText, Group: adapter.ConfigGroupPayout, Required: false, Secret: false, Display: true, Description: "可选：PayPlus 代付 API 根地址（如 https://sandbox-api.payplus.net，留空复用通道 api_base_url）"},
		{Key: "payout_app_id", Name: "代付 App ID", FieldType: adapter.FieldTypeText, Group: adapter.ConfigGroupPayout, Required: true, Secret: false, Display: true, Description: "PayPlus 代付请求头 AppId"},
		{Key: "payout_api_key", Name: "代付签名密钥 (AppKey)", FieldType: adapter.FieldTypePassword, Group: adapter.ConfigGroupPayout, Required: true, Secret: true, Display: false, Description: "PayPlus 代付 SHA-256 签名密钥 AppKey"},
	}
}
