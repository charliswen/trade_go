// Package config 定义渠道域 RPC 服务（channel-rpc）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// CredentialCryptoConf 定义用于加解密 t_channel_account.credentials_ciphertext 的版本化 AES-256-GCM 密钥环配置。
type CredentialCryptoConf struct {
	CurrentVersion string            `json:",optional"` // 当前主加密密钥版本号（如 "v1"）
	Keys           map[string]string `json:",optional"` // 版本号 -> 32 字节原始密钥或 64 位十六进制密钥（生产环境建议通过环境变量注入）
}

// HotCacheConf 定义通道高频配置（凭据、成本规则、产品、路由、错误码与银行映射）的二级缓存与热更新参数。
type HotCacheConf struct {
	AccountTTLSeconds int64  `json:",default=30"`                        // 解密后通道账号凭据的 L1 内存兜底 TTL（秒）
	RuleTTLSeconds    int64  `json:",default=60"`                        // 成本/产品/路由/映射规则的 L1 内存兜底 TTL（秒）
	RedisTTLSeconds   int64  `json:",default=300"`                       // 集合类规则在 L2 Redis 中的 TTL（秒）
	PubSubChannel     string `json:",default=channel:config:invalidate"` // 跨副本热更新 Redis Pub/Sub 广播频道名
}

// Config 包含 gRPC 服务端配置、trade_channel 数据库连接、Redis 缓存、凭据密钥环、热更新缓存与慢请求阈值。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_channel MySQL DSN
	}
	Cache                     cache.CacheConf      // Redis 行缓存与热更新 Pub/Sub 节点配置
	OpsRpc                    zrpc.RpcClientConf   `json:",optional"`     // 平台运维配置域 RPC 客户端（用于解析五类兜底域名池）
	CredentialCrypto          CredentialCryptoConf `json:",optional"`     // 通道子商户凭据加解密主密钥环
	HotCache                  HotCacheConf         `json:",optional"`     // 二级缓存与跨副本热更新参数
	LatencyTimeoutThresholdMs int64                `json:",default=5000"` // 上游耗时超过该毫秒数时在报文日志中标记 is_timeout=1
}
