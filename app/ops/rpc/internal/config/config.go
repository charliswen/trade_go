// Package config 定义平台运维与全局配置域 RPC 服务（ops-rpc）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// SecretCryptoConf 定义用于加解密自定义 SSL 私钥与敏感全局 KV 配置的版本化 AES-256-GCM 密钥环。
type SecretCryptoConf struct {
	CurrentVersion string            `json:",optional"` // 当前主加密密钥版本号（如 "v1"）
	Keys           map[string]string `json:",optional"` // 版本号 -> 32 字节原始密钥或 64 位十六进制密钥（生产环境建议通过环境变量注入）
}

// HotCacheConf 定义平台域名池与全局配置的二级缓存及跨服务热更新广播参数。
type HotCacheConf struct {
	L1TTLSeconds         int64  `json:",default=30"`                        // L1 进程内缓存兜底 TTL（秒）
	L2TTLSeconds         int64  `json:",default=300"`                       // L2 Redis 缓存 TTL（秒）
	PubSubChannel        string `json:",default=ops:config:invalidate"`     // ops-rpc 集群内热更新广播频道
	ChannelPubSubChannel string `json:",default=channel:config:invalidate"` // 域名池变更时联动通知 channel-rpc 集群的广播频道
}

// ProbeConf 定义域名 DNS/TLS/HTTPS 安全探活参数与证书临期预警阈值。
type ProbeConf struct {
	TimeoutMs                int64 `json:",default=6000"` // 单次 DNS/TLS/HTTPS 探活总超时（毫秒）
	SSLWarnDays              int32 `json:",default=30"`   // 证书剩余天数 <= 该阈值时标记为告警态
	AllowPrivateNetworkInDev bool  `json:",optional"`     // 仅非 pro 环境联调允许探测私网/回环地址，pro 模式恒定禁用
}

// Config 汇总 ops-rpc 全部运行配置。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_ops MySQL DSN
	}
	Cache        cache.CacheConf  // Redis 行缓存与热更新节点配置
	SecretCrypto SecretCryptoConf `json:",optional"` // SSL 私钥与敏感配置加解密密钥环
	HotCache     HotCacheConf     `json:",optional"` // 二级缓存与跨服务广播参数
	Probe        ProbeConf        `json:",optional"` // 域名探活安全策略参数
}
