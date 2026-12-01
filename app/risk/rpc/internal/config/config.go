// Package config 定义风控与预警域 RPC 服务（risk-rpc）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config 包含 gRPC 服务端配置、trade_risk 数据库连接与 Redis 缓存配置。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_risk MySQL DSN
	}
	Cache cache.CacheConf // Redis 行缓存配置
}
