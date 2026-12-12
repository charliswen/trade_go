// Package config 定义渠道域后台守护任务服务（channel-job）的配置结构。
package config

import "github.com/zeromicro/go-zero/core/stores/cache"

// CredentialCryptoConf 定义用于解密上游通道凭据与代理池认证信息的版本化 AES-256-GCM 密钥环。
type CredentialCryptoConf struct {
	CurrentVersion string            `json:",optional"`
	Keys           map[string]string `json:",optional"`
}

// OutboxRelayConf 定义 trade_channel.t_outbox_event 异步中继任务配置。
type OutboxRelayConf struct {
	Enabled               bool   `json:",default=true"`
	BatchSize             int    `json:",default=100"`
	PollIntervalSeconds   int    `json:",default=1"`
	MaxRetries            uint32 `json:",default=8"`
	PublishTimeoutSeconds int    `json:",default=5"`
	SinkMode              string `json:",default=redis_stream"` // redis_stream / http_bridge / log
	StreamPrefix          string `json:",default=trade:outbox:"` // SinkMode=redis_stream 时生效，全仓统一前缀
	BridgeEndpoint        string `json:",optional"`             // SinkMode=http_bridge 时生效
	BridgeBearerToken     string `json:",optional"`             // SinkMode=http_bridge 时生效
}

// BalanceSyncConf 定义上游渠道余额定时巡检刷新任务配置。
type BalanceSyncConf struct {
	Enabled             bool `json:",default=true"`
	IntervalSeconds     int  `json:",default=300"`
	PerCallTimeoutSec   int  `json:",default=15"`
	Concurrency         int  `json:",default=4"`
}

// Config 汇总 channel-job 所需的数据库、Redis、密钥环与后台任务调度配置。
type Config struct {
	Name string `json:",default=channel.job"`
	Mode string `json:",default=dev"` // 生产模式要求各进程配置独立发号节点
	DB   struct {
		DataSource string // trade_channel MySQL DSN
	}
	Cache            cache.CacheConf      `json:",optional"`
	CredentialCrypto CredentialCryptoConf `json:",optional"`
	OutboxRelay      OutboxRelayConf      `json:",optional"`
	BalanceSync      BalanceSyncConf      `json:",optional"`
}
