// Package config 定义代收交易域 RPC 服务（payin-rpc）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// CredentialCryptoConf 定义用于加解密代收商户 HMAC 对称密钥密文的版本化 AES-256-GCM 密钥环配置。
type CredentialCryptoConf struct {
	CurrentVersion string            `json:",default=v1"` // 当前主加密密钥版本号（如 "v1"）
	Keys           map[string]string `json:",optional"`   // 版本号 -> 32 字节原始密钥或 64 位十六进制密钥
	KeysHex        map[string]string `json:",optional"`   // 兼容旧配置字段（版本号 -> 64 位 Hex 密钥）
}

// Config 包含 gRPC 服务端配置、trade_payin 数据库连接以及依赖的商户/渠道/账务/通知/风控 RPC 与密钥环配置。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_payin MySQL DSN
	}
	Cache            cache.CacheConf      // Redis 行缓存配置
	CredentialCrypto CredentialCryptoConf `json:",optional"`   // 商户 HMAC 对称密钥加解密主密钥环
	MerchantRpc      zrpc.RpcClientConf   `json:",optional"`   // 商户域 RPC（准入校验/分组/代理链）
	ChannelRpc       zrpc.RpcClientConf   // 渠道域 RPC（代收不直连任何外部 PSP）
	LedgerRpc        zrpc.RpcClientConf   `json:",optional"`   // 账务域 RPC（成功入账/退款扣款）
	NotifyRpc        zrpc.RpcClientConf   `json:",optional"`   // 商户通知域 RPC（异步回调投递）
	RiskRpc          zrpc.RpcClientConf   `json:",optional"`          // 事前风控评估 RPC
	RiskTimeoutMs    int                  `json:",default=1500"`      // 事前风控评估同步超时（毫秒）
	RiskDegradeMode  string               `json:",default=fail_open"` // 风控 RPC 异常降级模式（fail_open: 放行记录告警 / fail_closed: 拦截拒单）
	OrderExpireMins  int                  `json:",default=30"`        // 默认代收订单过期分钟数
	Maintenance      struct {
		IntervalSeconds int `json:",default=15"` // 后台自愈巡检周期（秒；<=0 禁用）
		BatchSize       int `json:",default=50"` // 单轮最大补偿订单数
	}
	OutboxRelay struct {
		Enabled             bool   `json:",default=true"` // 是否启用 trade_payin.t_outbox_event 后台中继
		PollIntervalSeconds int    `json:",default=5"`    // 轮询周期（秒）
		BatchSize           int    `json:",default=100"`  // 单批捞取事件数
		StreamPrefix        string `json:",default=trade:outbox:"`
	}
}
