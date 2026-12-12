// Package config 定义账务清结算域 RPC 服务（ledger-rpc）的配置结构与生产模式 PCI DSS 护栏。
package config

import (
	"fmt"
	"strings"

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
		AllowOutbound bool   `json:",default=false"` // PCI DSS 护栏：默认禁止公网出站同步，仅非 pro 环境且显式开启时允许
		BaseURL       string `json:",optional"`      // 可选：私有化内网 Nager.Date 节假日源根地址（禁止默认公网地址）
		TimeoutMs     int    `json:",default=10000"` // 上游拉取 HTTP 超时时间（毫秒）
	} `json:",optional"`
	SettlementWorker struct {
		Enabled         bool `json:",default=true"` // 是否启用到期 D+N/T+N 待结算与到期滚保自动释放后台协程
		IntervalSeconds int  `json:",default=60"`   // 扫描周期（秒）
		BatchSize       int  `json:",default=100"`  // 单批最大释放条数
	} `json:",optional"`
	OutboxRelay struct {
		Enabled             bool   `json:",default=true"` // 是否启用 trade_ledger.t_outbox_event 后台中继
		PollIntervalSeconds int    `json:",default=5"`    // 轮询周期（秒）
		BatchSize           int    `json:",default=100"`  // 单批捞取事件数
		StreamPrefix        string `json:",default=trade:outbox:"`
	}
}

// ValidateConfig 在生产模式（Mode == "pro"）下强制校验 PCI DSS 安全基线（Fail-Fast）：
// 1. 账务核心服务严禁开启公网节假日同步出站（HolidaySync.AllowOutbound 必须为 false）；
// 2. 数据库连接串严禁使用开发占位口令（change_me / dev-only），且必须启用 TLS（tls=true / preferred / custom）；
// 3. Redis 缓存节点在生产模式必须启用 TLS（Tls: true）并配置访问口令。
func ValidateConfig(c Config) error {
	if !strings.EqualFold(strings.TrimSpace(c.Mode), "pro") {
		return nil
	}
	if c.HolidaySync.AllowOutbound {
		return fmt.Errorf("ledger-rpc: HolidaySync.AllowOutbound must be false in pro mode (PCI DSS zero-egress)")
	}
	dsn := strings.TrimSpace(c.DB.DataSource)
	if dsn == "" {
		return fmt.Errorf("ledger-rpc: DB.DataSource is required in pro mode")
	}
	lowerDSN := strings.ToLower(dsn)
	if strings.Contains(lowerDSN, "change_me") || strings.Contains(lowerDSN, "change-me") || strings.Contains(lowerDSN, "dev-only") {
		return fmt.Errorf("ledger-rpc: DB.DataSource must not use a development placeholder password in pro mode")
	}
	if !strings.Contains(lowerDSN, "tls=") || strings.Contains(lowerDSN, "tls=false") || strings.Contains(lowerDSN, "tls=skip-verify") {
		return fmt.Errorf("ledger-rpc: DB.DataSource must enforce verified TLS (tls=true or custom CA) in pro mode")
	}
	for i, node := range c.Cache {
		if !node.Tls {
			return fmt.Errorf("ledger-rpc: Cache[%d] must enable TLS (Tls: true) in pro mode", i)
		}
		lowerPass := strings.ToLower(strings.TrimSpace(node.Pass))
		if lowerPass == "" || strings.Contains(lowerPass, "change_me") || strings.Contains(lowerPass, "change-me") || strings.Contains(lowerPass, "dev-only") {
			return fmt.Errorf("ledger-rpc: Cache[%d] must configure a non-placeholder password in pro mode", i)
		}
	}
	return nil
}
