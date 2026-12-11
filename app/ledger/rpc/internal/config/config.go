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
	Cache       cache.CacheConf    // Redis 行缓存配置
	MerchantRpc zrpc.RpcClientConf `json:",optional"` // 可选：商户域 RPC（提现前校验商户状态与分币种提现权限）
	HolidaySync struct {
		BaseURL   string `json:",default=https://date.nager.at"` // Nager.Date 节假日源根地址（支持内网 Docker 私有化部署）
		TimeoutMs int    `json:",default=10000"`                 // 上游拉取 HTTP 超时时间（毫秒）
	} `json:",optional"`
	OutboxRelay struct {
		Enabled             bool   `json:",default=true"` // 是否启用 trade_ledger.t_outbox_event 后台中继
		PollIntervalSeconds int    `json:",default=5"`    // 轮询周期（秒）
		BatchSize           int    `json:",default=100"`  // 单批捞取事件数
		StreamPrefix        string `json:",default=trade:outbox:"`
	}
}
