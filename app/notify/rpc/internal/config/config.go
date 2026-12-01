// Package config 定义商户回调通知域 RPC 服务（notify-rpc）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config 包含 gRPC 服务端配置、trade_notify 数据库连接与 Redis 缓存配置。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_notify MySQL DSN
	}
	Cache cache.CacheConf // Redis 行缓存配置
}
