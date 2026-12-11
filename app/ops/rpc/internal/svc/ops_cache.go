package svc

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"trade_go/app/ops/domain"
	"trade_go/app/ops/model"
	"trade_go/pkg/hotcache"
)

// Ops 热更新缓存作用域常量。
const (
	CacheScopeDomain = "domain" // 平台五类域名池（t_ops_domain）
	CacheScopeConfig = "config" // 平台全局 KV 参数（t_ops_config）
)

// EffectiveDomains 为领域包五类兜底域名结构的类型别名。
type EffectiveDomains = domain.EffectiveDomains

// OpsConfigCache 管理平台域名池与全局参数的 L1+L2 二级缓存，并在域名池变更时联动广播 channel-rpc 失效缓存。
type OpsConfigCache struct {
	db                 sqlx.SqlConn
	manager            *hotcache.Manager
	channelBroadcaster hotcache.Broadcaster
	domains            *hotcache.Cache[[]model.TOpsDomain]
}

// NewOpsConfigCache 创建 ops 域二级缓存并注册至 hotcache.Manager。
func NewOpsConfigCache(
	db sqlx.SqlConn,
	l2 hotcache.L2Store,
	manager *hotcache.Manager,
	channelBroadcaster hotcache.Broadcaster,
	l1TTL, l2TTL time.Duration,
) *OpsConfigCache {
	if l1TTL <= 0 {
		l1TTL = 30 * time.Second
	}
	if l2TTL <= 0 {
		l2TTL = 5 * time.Minute
	}
	oc := &OpsConfigCache{
		db:                 db,
		manager:            manager,
		channelBroadcaster: channelBroadcaster,
		domains: hotcache.New[[]model.TOpsDomain](hotcache.Options{
			L1TTL:    l1TTL,
			L2TTL:    l2TTL,
			L2Prefix: "hotcache:ops:domain:",
			L2:       l2,
		}),
	}
	if manager != nil {
		manager.Register(CacheScopeDomain, oc.domains)
	}
	return oc
}

// GetActiveDomains 读取所有启用中的平台域名（按 is_default DESC, id ASC 排序）。
func (c *OpsConfigCache) GetActiveDomains(ctx context.Context) ([]model.TOpsDomain, error) {
	if c == nil || c.domains == nil {
		return nil, nil
	}
	return c.domains.GetOrLoad(ctx, "active", func(loadCtx context.Context) ([]model.TOpsDomain, error) {
		var rows []model.TOpsDomain
		const q = "SELECT `id`,`domain_name`,`domain_type`,`domain_url`,`country_code`,`region`,`is_default`," +
			"`cname_target`,`dns_verified`,`ssl_mode`,`ssl_cert_pem`,`ssl_key_ciphertext`,`ssl_issuer`,`ssl_expires_at`," +
			"`ssl_days_left`,`latency_ms`,`last_check_status`,`last_check_error`,`last_check_at`,`status`,`remark`,`created_at`,`updated_at` " +
			"FROM `t_ops_domain` WHERE `status` = 1 ORDER BY `is_default` DESC, `id` ASC"
		if err := c.db.QueryRowsCtx(loadCtx, &rows, q); err != nil {
			return nil, err
		}
		return rows, nil
	})
}

// ResolveDefaultDomains 从二级缓存解析指定国家（或全球）的五类兜底域名。
func (c *OpsConfigCache) ResolveDefaultDomains(ctx context.Context, countryCode string) EffectiveDomains {
	if c == nil {
		return EffectiveDomains{}
	}
	rows, err := c.GetActiveDomains(ctx)
	if err != nil {
		return EffectiveDomains{}
	}
	return domain.ResolveDefaultDomainsFromRows(rows, countryCode)
}

// InvalidateDomains 清理本域域名池缓存，并同步向 ops-rpc 与 channel-rpc 集群广播热更新通知。
func (c *OpsConfigCache) InvalidateDomains(ctx context.Context, reason string) error {
	if c == nil {
		return nil
	}
	if c.domains != nil {
		_ = c.domains.Delete(ctx, "active")
	}
	var err error
	if c.manager != nil {
		err = c.manager.NotifyChange(ctx, CacheScopeDomain, "", reason)
	}
	// 联动向 channel-rpc 集群广播 domain 与 channel 作用域失效，保证通道回调/收银台兜底域名零重启即时生效
	if c.channelBroadcaster != nil {
		now := time.Now().UnixMilli()
		_ = c.channelBroadcaster.Publish(ctx, hotcache.InvalidationEvent{
			Scope:    CacheScopeDomain,
			Reason:   "ops:" + reason,
			AtUnixMs: now,
		})
		_ = c.channelBroadcaster.Publish(ctx, hotcache.InvalidationEvent{
			Scope:    "channel",
			Reason:   "ops:" + reason,
			AtUnixMs: now,
		})
	}
	return err
}

// Close 释放跨服务广播连接。
func (c *OpsConfigCache) Close() {
	if c != nil && c.channelBroadcaster != nil {
		_ = c.channelBroadcaster.Close()
	}
}
