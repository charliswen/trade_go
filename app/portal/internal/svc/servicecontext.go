// Package svc 组装 portal 商户门户服务所需的健康探针、JWT 管理器与下游业务 RPC 客户端。
package svc

import (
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

// NewServiceContext 初始化 portal 服务上下文。
func NewServiceContext(c config.Config) *ServiceContext {
	ttl := time.Duration(c.Auth.TokenTTLSeconds) * time.Second
	jwtMgr, err := auth.NewJWTManager(c.Auth.JWTSecret, ttl)
	if err != nil {
		panic(err)
	}
	return &ServiceContext{
		Config:      c,
		HealthProbe: health.NewProbe(c.Name, 2*time.Second),
		JWT:         jwtMgr,
		MerchantRpc: merchant.NewMerchant(zrpc.MustNewClient(c.MerchantRpc)),
		ChannelRpc:  channel.NewChannel(zrpc.MustNewClient(c.ChannelRpc)),
		LedgerRpc:   ledger.NewLedger(zrpc.MustNewClient(c.LedgerRpc)),
		PayinRpc:    payin.NewPayin(zrpc.MustNewClient(c.PayinRpc)),
		PayoutRpc:   payout.NewPayout(zrpc.MustNewClient(c.PayoutRpc)),
		NotifyRpc:   notify.NewNotify(zrpc.MustNewClient(c.NotifyRpc)),
	}
}
