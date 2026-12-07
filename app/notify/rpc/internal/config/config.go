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
		HTTPTimeoutMs        int    `json:",default=8000"`  // 单次向商户 POST 回调超时（毫秒）
		SignSecret           string `json:",optional"`      // 平台默认回调回签密钥（HMAC-SHA256，可选）
		MaxRetryCount        int    `json:",default=8"`     // 最大自动重试次数
		RetryIntervalSeconds int    `json:",default=10"`    // 后台重试扫描周期（秒；<=0 禁用后台循环）
		RetryBatchSize       int    `json:",default=50"`    // 单轮最多拉取重试任务数
	}
}
