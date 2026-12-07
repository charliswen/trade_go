// Package config 定义统计报表域 RPC 服务（analytics-rpc）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config 包含 gRPC 服务端配置、trade_analytics 数据库连接、Redis 缓存与异步报表导出存储路径。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_analytics MySQL DSN
	}
	Cache     cache.CacheConf // Redis 行缓存配置
	ExportDir string          `json:",default=/tmp/trade_exports"` // 本地/挂载导出文件目录
}
