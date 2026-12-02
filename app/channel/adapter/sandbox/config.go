// Package sandbox 提供全场景、带内存状态机与真实 HMAC 验签的内置沙盒测试通道（sandbox_psp），
// 用于前后端联调、QA 回归及自动化合规测试，覆盖代收、预授权、退款、代付、代付取消、回执单、回调、余额、对账与汇率查询全链路。
package sandbox

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/channel/adapter"
)

const (
	// AdapterCode 为沙盒测试通道的固定适配器编码。
	AdapterCode = "sandbox_psp"

	// ExtraScenarioKey 为请求 Extra 中显式指定沙盒测试场景的键名。
	ExtraScenarioKey = "sandbox_scenario"

	// HeaderTimestamp 为沙盒回调请求中的 Unix 秒级时间戳请求头。
	HeaderTimestamp = "X-Sandbox-Timestamp"
	// HeaderSignature 为沙盒回调请求中的 HMAC-SHA256 十六进制签名请求头。
	HeaderSignature = "X-Sandbox-Signature"

	// 默认沙盒配置值，允许零配置开箱即用。
	defaultMerchantID       = "SBX_MERCHANT_001"
	defaultAPIKey           = "sbx_test_api_key_default"
	defaultWebhookSecret    = "sbx_test_webhook_secret_default"
	defaultClockSkewSeconds = int64(300)
)

// 沙盒确定性测试场景枚举常量，可通过 req.Extra["sandbox_scenario"] 显式触发。
const (
	ScenarioPending        = "PENDING"         // 常规受理中（需等待回调或查单）
	ScenarioSuccess        = "SUCCESS"         // 立即终态成功
	ScenarioRequires3DS    = "REQUIRES_3DS"    // 国际卡 3DS 挑战（REQUIRES_ACTION）
	ScenarioFinalFail      = "FINAL_FAIL"      // 明确终态失败
	ScenarioPartialSuccess = "PARTIAL_SUCCESS" // 部分成功（60% 成功 + 40% 失败/少付）
	ScenarioOverpaid       = "OVERPAID"        // 超额收款终态（实付 110%）
	ScenarioTimeoutUnknown = "TIMEOUT_UNKNOWN" // 模拟上游超时/5xx，强制返回 UNKNOWN
)

// Config 定义沙盒测试通道从 AccountCredentials.ConfigJSON 解析出的可配置参数。
type Config struct {
	MerchantID        string            `json:"merchant_id"`         // 沙盒商户号
	APIKey            string            `json:"api_key"`             // 模拟出站鉴权 API Key（日志中必须脱敏）
	WebhookSecret     string            `json:"webhook_secret"`      // 回调 HMAC-SHA256 签名密钥
	EnableMagicAmount *bool             `json:"enable_magic_amount"` // 是否启用魔术金额尾数触发场景（默认 true）
	SimulatedDelayMs  int64             `json:"simulated_delay_ms"`  // 模拟上游网络延迟毫秒数（默认 0）
	ClockSkewSeconds  int64             `json:"clock_skew_seconds"`  // 回调防重放允许的最大时间偏移秒数（默认 300s）
	InitialBalances   map[string]string `json:"initial_balances"`    // 初始币种可用余额覆盖（如 {"USD":"50000.00"}）
}

// MagicAmountEnabled 返回是否开启魔术金额尾数场景触发（未显式配置时默认开启）。
func (c Config) MagicAmountEnabled() bool {
	if c.EnableMagicAmount == nil {
		return true
	}
	return *c.EnableMagicAmount
}

// ParseConfig 解析通道账号凭证（自动合并解密后的 ConfigJSON 与非敏感 ExtraConfig）并填充安全默认值。
func ParseConfig(cred adapter.AccountCredentials) (Config, error) {
	cfg := Config{
		MerchantID:       strings.TrimSpace(cred.MID),
		APIKey:           defaultAPIKey,
		WebhookSecret:    defaultWebhookSecret,
		ClockSkewSeconds: defaultClockSkewSeconds,
	}
	if len(cred.ConfigJSON) > 0 {
		if err := json.Unmarshal(cred.ConfigJSON, &cfg); err != nil {
			return Config{}, fmt.Errorf("%w: invalid sandbox config json: %v", adapter.ErrInvalidCredentials, err)
		}
	}
	// 兼容通过 ValidateAndSplitConfig 拆分到 ExtraConfig 的非敏感配置字段
	if len(cred.ExtraConfig) > 0 {
		if extraBytes, err := json.Marshal(cred.ExtraConfig); err == nil {
			var extraCfg Config
			if err := json.Unmarshal(extraBytes, &extraCfg); err == nil {
				if cfg.MerchantID == "" && extraCfg.MerchantID != "" {
					cfg.MerchantID = extraCfg.MerchantID
				}
				if cfg.EnableMagicAmount == nil && extraCfg.EnableMagicAmount != nil {
					cfg.EnableMagicAmount = extraCfg.EnableMagicAmount
				}
				if cfg.SimulatedDelayMs == 0 && extraCfg.SimulatedDelayMs > 0 {
					cfg.SimulatedDelayMs = extraCfg.SimulatedDelayMs
				}
				if cfg.ClockSkewSeconds == defaultClockSkewSeconds && extraCfg.ClockSkewSeconds > 0 {
					cfg.ClockSkewSeconds = extraCfg.ClockSkewSeconds
				}
				if len(cfg.InitialBalances) == 0 && len(extraCfg.InitialBalances) > 0 {
					cfg.InitialBalances = extraCfg.InitialBalances
				}
			}
		}
	}
	if strings.TrimSpace(cfg.MerchantID) == "" {
		cfg.MerchantID = defaultMerchantID
	}
	if strings.TrimSpace(cfg.APIKey) == "" {
		cfg.APIKey = defaultAPIKey
	}
	if strings.TrimSpace(cfg.WebhookSecret) == "" {
		cfg.WebhookSecret = defaultWebhookSecret
	}
	if cfg.ClockSkewSeconds <= 0 {
		cfg.ClockSkewSeconds = defaultClockSkewSeconds
	}
	return cfg, nil
}

// ResolveScenario 根据显式 Extra["sandbox_scenario"] 与可选魔术金额尾数确定本次沙盒模拟场景。
// 优先级：显式参数 > 魔术金额尾数（.01成功 / .02 3DS / .03失败 / .04部分成功 / .05超额收款 / .99超时UNKNOWN）> 默认 PENDING。
func ResolveScenario(extra map[string]any, amount decimal.Decimal, enableMagic bool) string {
	if extra != nil {
		if raw, ok := extra[ExtraScenarioKey]; ok {
			if s, ok := raw.(string); ok {
				if norm := strings.ToUpper(strings.TrimSpace(s)); norm != "" {
					return norm
				}
			}
		}
	}
	if !enableMagic || amount.LessThanOrEqual(decimal.Zero) {
		return ScenarioPending
	}
	// 提取金额小数点后两位分值（例如 100.99 -> 99）
	cents := amount.Mul(decimal.NewFromInt(100)).Round(0).Mod(decimal.NewFromInt(100)).IntPart()
	switch cents {
	case 1:
		return ScenarioSuccess
	case 2:
		return ScenarioRequires3DS
	case 3:
		return ScenarioFinalFail
	case 4:
		return ScenarioPartialSuccess
	case 5:
		return ScenarioOverpaid
	case 99:
		return ScenarioTimeoutUnknown
	default:
		return ScenarioPending
	}
}
