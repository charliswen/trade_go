// Package config 定义代收交易域 RPC 服务（payin-rpc）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config 包含 gRPC 服务端配置、trade_payin 数据库连接以及依赖的渠道与风控 RPC 客户端配置。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_payin MySQL DSN
	}
	Cache      cache.CacheConf    // Redis 行缓存配置
	ChannelRpc zrpc.RpcClientConf // 渠道域 RPC（代收不直连任何外部 PSP）
	RiskRpc    zrpc.RpcClientConf // 事前风控评估 RPC
}
