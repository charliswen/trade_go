// Package svc 组装 portal 商户门户服务所需的健康探针、JWT 管理器与下游业务 RPC 客户端。
package svc

import (
	"os"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/zrpc"

	"trade_go/app/channel/rpc/channel"
	"trade_go/app/ledger/rpc/ledger"
	"trade_go/app/merchant/rpc/merchant"
	"trade_go/app/notify/rpc/notify"
	"trade_go/app/payin/rpc/payin"
	"trade_go/app/payout/rpc/payout"
	"trade_go/app/portal/auth"
	"trade_go/app/portal/internal/config"
	"trade_go/pkg/health"
)

const defaultDevPortalJWTSecret = "dev-portal-jwt-secret-change-in-production-32b"

// ServiceContext 保存 portal 全局共享依赖。
type ServiceContext struct {
	Config      config.Config
	HealthProbe *health.Probe
	JWT         *auth.JWTManager
	MerchantRpc merchant.Merchant
	ChannelRpc  channel.Channel
	LedgerRpc   ledger.Ledger
	PayinRpc    payin.Payin
	PayoutRpc   payout.Payout
	NotifyRpc   notify.Notify
}

// NewServiceContext 初始化 portal 服务上下文；生产模式（pro）严禁使用内置开发默认 JWT 密钥且强制启用分布式会话吊销与 15 分钟空闲超时。
func NewServiceContext(c config.Config) *ServiceContext {
	secret := strings.TrimSpace(os.Getenv("PORTAL_JWT_SECRET"))
	if secret == "" {
		secret = strings.TrimSpace(c.Auth.JWTSecret)
	}
	if err := config.ValidateConfig(c, secret); err != nil {
		panic(err)
	}
	ttl := time.Duration(c.Auth.TokenTTLSeconds) * time.Second
	jwtMgr, err := auth.NewJWTManager(secret, ttl)
	if err != nil {
		panic(err)
	}
	if c.Auth.IdleTimeoutSeconds > 0 {
		jwtMgr.SetIdleTimeout(time.Duration(c.Auth.IdleTimeoutSeconds) * time.Second)
	}
	var redisStore *auth.RedisSessionStore
	if len(c.Redis.Addrs) > 0 {
		addrs := make([]string, 0, len(c.Redis.Addrs))
		for _, a := range c.Redis.Addrs {
			if t := strings.TrimSpace(a); t != "" {
				addrs = append(addrs, t)
			}
		}
		if len(addrs) > 0 {
			redisStore = auth.NewRedisSessionStore(addrs, c.Redis.Password)
			jwtMgr.SetSessionStore(redisStore)
		}
	}
	merchantZRPC := zrpc.MustNewClient(c.MerchantRpc)
	channelZRPC := zrpc.MustNewClient(c.ChannelRpc)
	ledgerZRPC := zrpc.MustNewClient(c.LedgerRpc)
	payinZRPC := zrpc.MustNewClient(c.PayinRpc)
	payoutZRPC := zrpc.MustNewClient(c.PayoutRpc)
	notifyZRPC := zrpc.MustNewClient(c.NotifyRpc)

	probe := health.NewProbe(c.Name, 2*time.Second)
	if redisStore != nil {
		probe.Register("redis_session", redisStore.Ping)
	}
	probe.Register("merchant_rpc", health.ZRPCClientChecker("merchant_rpc", merchantZRPC))
	probe.RegisterOptional("channel_rpc", health.ZRPCClientChecker("channel_rpc", channelZRPC))
	probe.RegisterOptional("ledger_rpc", health.ZRPCClientChecker("ledger_rpc", ledgerZRPC))
	probe.RegisterOptional("payin_rpc", health.ZRPCClientChecker("payin_rpc", payinZRPC))
	probe.RegisterOptional("payout_rpc", health.ZRPCClientChecker("payout_rpc", payoutZRPC))
	probe.RegisterOptional("notify_rpc", health.ZRPCClientChecker("notify_rpc", notifyZRPC))

	return &ServiceContext{
		Config:      c,
		HealthProbe: probe,
		JWT:         jwtMgr,
		MerchantRpc: merchant.NewMerchant(merchantZRPC),
		ChannelRpc:  channel.NewChannel(channelZRPC),
		LedgerRpc:   ledger.NewLedger(ledgerZRPC),
		PayinRpc:    payin.NewPayin(payinZRPC),
		PayoutRpc:   payout.NewPayout(payoutZRPC),
		NotifyRpc:   notify.NewNotify(notifyZRPC),
	}
}
