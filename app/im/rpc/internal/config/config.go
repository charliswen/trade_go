// Package config 定义 IM 群机器人域 RPC 服务（im-rpc）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config 包含 gRPC 服务端配置、trade_im 数据库连接以及群内查单/审批所需的账务和交易 RPC 客户端配置。
type Config struct {
	zrpc.RpcServerConf
	DB struct {
		DataSource string // trade_im MySQL DSN
	}
	Cache               cache.CacheConf    // Redis 行缓存配置
	AllowPrivateNetwork bool               `json:",optional"` // 是否允许向内网/回环地址推送 IM Webhook（仅非 pro 本地联调显式开启）
	TelegramAPIBaseURL  string             `json:",optional"` // Telegram Bot API 根地址（默认 https://api.telegram.org，单测/内网代理可覆盖）
	LedgerRpc           zrpc.RpcClientConf // 群指令查余额/审批调用账务 RPC
	PayinRpc            zrpc.RpcClientConf // 群指令查代收单调用代收 RPC
	PayoutRpc           zrpc.RpcClientConf // 群指令查代付单/二次确认调用代付 RPC
	RetryWorker         struct {
		IntervalSeconds int `json:",default=15"` // 失败告警消息退避重试扫描周期（秒；<=0 禁用）
		BatchSize       int `json:",default=50"` // 单轮最多重试条数
		MaxRetryCount   int `json:",default=5"`  // 最大重试次数（超出转入 status=4 发送失败）
	}
	OutboxRelay struct {
		Enabled             bool   `json:",default=true"` // 是否启用 trade_im.t_outbox_event 后台中继
		PollIntervalSeconds int    `json:",default=5"`    // 轮询周期（秒）
		BatchSize           int    `json:",default=100"`  // 单批捞取事件数
		StreamPrefix        string `json:",default=trade:outbox:"`
	}
}
