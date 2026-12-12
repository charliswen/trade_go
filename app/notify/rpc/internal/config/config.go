// Package config 定义商户回调通知域 RPC 服务（notify-rpc）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config 包含 gRPC 服务端配置、trade_notify 数据库连接、Redis 缓存与异步投递参数。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_notify MySQL DSN
	}
	Cache   cache.CacheConf // Redis 行缓存配置
	Webhook struct {
		HTTPTimeoutMs        int    `json:",default=8000"` // 单次向商户 POST 回调超时（毫秒）
		RSAPrivateKeyPEM     string `json:",optional"`     // 平台回调回签 RSA2 私钥 PEM/Base64（亦支持环境变量 TRADE_NOTIFY_RSA_PRIVATE_KEY_PEM；pro 模式强制必填）
		PlatformKeyVersion   string `json:",default=v1"`   // 平台 RSA2 密钥版本号（写入 X-Key-Version，与商户接入配置 platform_key_ver 对齐）
		SignSecret           string `json:",optional"`     // 非 pro 兼容模式对称 HMAC-SHA256 回调密钥（pro 模式禁用共享对称密钥）
		AllowPrivateNetwork  bool   `json:",optional"`     // 是否允许向内网/回环地址推送回调（仅非 pro 本地联调显式开启，pro 模式启动即阻断）
		AsyncConcurrency     int    `json:",default=32"`   // 首次异步投递最大并发协程数（超出时背压由后台阶梯重试平滑兜底）
		MaxRetryCount        int    `json:",default=8"`    // 最大自动重试次数
		RetryIntervalSeconds int    `json:",default=10"`   // 后台重试扫描周期（秒；<=0 禁用后台循环）
		RetryBatchSize       int    `json:",default=50"`   // 单轮最多拉取重试任务数
	}
	OutboxRelay struct {
		Enabled             bool   `json:",default=true"` // 是否启用 trade_notify.t_outbox_event 后台中继
		PollIntervalSeconds int    `json:",default=5"`    // 轮询周期（秒）
		BatchSize           int    `json:",default=100"`  // 单批捞取事件数
		StreamPrefix        string `json:",default=trade:outbox:"`
	}
	PayinRpc  zrpc.RpcClientConf `json:",optional"` // 可选：回写代收订单 notify_status 终态
	PayoutRpc zrpc.RpcClientConf `json:",optional"` // 可选：回写代付订单 notify_status 终态
}
