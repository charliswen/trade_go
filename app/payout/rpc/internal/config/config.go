// Package config 定义代付交易域 RPC 服务（payout-rpc）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// CredentialCryptoConf 定义用于加解密代付商户 HMAC 对称密钥密文的版本化 AES-256-GCM 密钥环配置。
type CredentialCryptoConf struct {
	CurrentVersion string            `json:",optional"` // 当前主加密密钥版本号（如 "v1"）
	Keys           map[string]string `json:",optional"` // 版本号 -> 32 字节原始密钥或 64 位十六进制密钥
}

// Config 包含 gRPC 服务端配置、trade_payout 数据库连接以及渠道、账务、风控 RPC 与密钥环配置。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_payout MySQL DSN
	}
	Cache            cache.CacheConf      // Redis 行缓存配置
	CredentialCrypto CredentialCryptoConf `json:",optional"` // 商户 HMAC 对称密钥加解密主密钥环
	ChannelRpc       zrpc.RpcClientConf   // 渠道域 RPC（代付不直连任何外部 PSP）
	LedgerRpc        zrpc.RpcClientConf   // 账务域 RPC（代付冻结、结算与确认退回）
	RiskRpc          zrpc.RpcClientConf   // 事前风控评估 RPC
}
