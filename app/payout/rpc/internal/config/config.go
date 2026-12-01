// Package config 定义代付交易域 RPC 服务（payout-rpc）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config 包含 gRPC 服务端配置、trade_payout 数据库连接以及渠道、账务、风控 RPC 客户端配置。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_payout MySQL DSN
	}
	Cache      cache.CacheConf    // Redis 行缓存配置
	ChannelRpc zrpc.RpcClientConf // 渠道域 RPC（代付不直连任何外部 PSP）
	LedgerRpc  zrpc.RpcClientConf // 账务域 RPC（代付冻结、结算与确认退回）
	RiskRpc    zrpc.RpcClientConf // 事前风控评估 RPC
}
