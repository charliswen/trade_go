// Package config 定义代付交易域 RPC 服务（payout-rpc）的配置结构与生产模式 PCI DSS 护栏。
package config

import (
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// CredentialCryptoConf 定义用于加解密代付商户 HMAC 对称密钥密文的版本化 AES-256-GCM 密钥环配置（与代收域独立）。
type CredentialCryptoConf struct {
	CurrentVersion string            `json:",default=v1"` // 当前主加密密钥版本号（如 "v1"）
	Keys           map[string]string `json:",optional"`   // 版本号 -> 32 字节原始密钥或 64 位十六进制密钥
	KeysHex        map[string]string `json:",optional"`   // 兼容旧配置字段（版本号 -> 64 位 Hex 密钥）
}

// Config 包含 gRPC 服务端配置、trade_payout 数据库连接以及商户/渠道/账务/通知/风控 RPC 与密钥环配置。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_payout MySQL DSN
	}
	Cache            cache.CacheConf      // Redis 行缓存配置
	CredentialCrypto CredentialCryptoConf `json:",optional"` // 商户 HMAC 对称密钥加解密主密钥环
	MerchantRpc      zrpc.RpcClientConf   `json:",optional"` // 商户域 RPC（准入校验/分组/代理链）
	ChannelRpc       zrpc.RpcClientConf   // 渠道域 RPC（代付不直连任何外部 PSP）
	LedgerRpc        zrpc.RpcClientConf   // 账务域 RPC（代付预冻结、终态结算与解冻退回）
	NotifyRpc        zrpc.RpcClientConf   `json:",optional"` // 商户通知域 RPC（异步回调投递）
	RiskRpc          zrpc.RpcClientConf   `json:",optional"`               // 事前风控评估 RPC
	RiskTimeoutMs    int                  `json:",default=1500"`           // 事前风控评估同步超时（毫秒）
	RiskDegradeMode  string               `json:",default=manual_confirm"` // 风控 RPC 异常降级模式（manual_confirm: 转人工二次确认 / fail_closed: 拦截 / fail_open: 放行）
	Maintenance      struct {
		IntervalSeconds int `json:",default=15"` // 后台自愈巡检周期（秒；<=0 禁用）
		BatchSize       int `json:",default=50"` // 单轮最大补偿记录数
	}
	OutboxRelay struct {
		Enabled             bool   `json:",default=true"` // 是否启用 trade_payout.t_outbox_event 后台中继（含冻结回滚补偿消费）
		PollIntervalSeconds int    `json:",default=5"`    // 轮询周期（秒）
		BatchSize           int    `json:",default=100"`  // 单批捞取事件数
		StreamPrefix        string `json:",default=trade:outbox:"`
	}
}

// ValidateConfig 在生产模式（Mode == "pro"）下强校验代付域 PCI DSS 安全基线（Fail-Fast）：
// 1. 数据库连接串严禁使用开发占位口令（change_me / dev-only），且必须启用经校验的 TLS；
// 2. Redis 缓存节点必须启用 TLS 并配置非占位访问口令。
func ValidateConfig(c Config) error {
	if !strings.EqualFold(strings.TrimSpace(c.Mode), "pro") {
		return nil
	}
	dsn := strings.TrimSpace(c.DB.DataSource)
	if dsn == "" {
		return fmt.Errorf("payout-rpc: DB.DataSource is required in pro mode")
	}
	lowerDSN := strings.ToLower(dsn)
	if strings.Contains(lowerDSN, "change_me") || strings.Contains(lowerDSN, "change-me") || strings.Contains(lowerDSN, "dev-only") {
		return fmt.Errorf("payout-rpc: DB.DataSource must not use a development placeholder password in pro mode")
	}
	if !strings.Contains(lowerDSN, "tls=") || strings.Contains(lowerDSN, "tls=false") || strings.Contains(lowerDSN, "tls=skip-verify") {
		return fmt.Errorf("payout-rpc: DB.DataSource must enforce verified TLS (tls=true or custom CA) in pro mode")
	}
	for i, node := range c.Cache {
		if !node.Tls {
			return fmt.Errorf("payout-rpc: Cache[%d] must enable TLS (Tls: true) in pro mode", i)
		}
		lowerPass := strings.ToLower(strings.TrimSpace(node.Pass))
		if lowerPass == "" || strings.Contains(lowerPass, "change_me") || strings.Contains(lowerPass, "change-me") || strings.Contains(lowerPass, "dev-only") {
			return fmt.Errorf("payout-rpc: Cache[%d] must configure a non-placeholder password in pro mode", i)
		}
	}
	return nil
}
