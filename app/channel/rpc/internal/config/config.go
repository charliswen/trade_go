// Package config 定义渠道域 RPC 服务（channel-rpc）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config 包含 gRPC 服务端配置、trade_channel 数据库连接、Redis 缓存与上游慢请求超时阈值。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_channel MySQL DSN
	}
	Cache                     cache.CacheConf // Redis 行缓存配置
	LatencyTimeoutThresholdMs int64           `json:",default=5000"` // 上游耗时超过该毫秒数时在报文日志中标记 is_timeout=1
}
