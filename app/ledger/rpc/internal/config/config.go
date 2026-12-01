// Package config 定义账务清结算域 RPC 服务（ledger-rpc）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config 包含 gRPC 服务端配置、trade_ledger 数据库连接与 Redis 缓存配置。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_ledger MySQL DSN
	}
	Cache cache.CacheConf // Redis 行缓存配置
}
