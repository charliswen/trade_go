// Package svc 组装 portal 商户门户服务所需的健康探针与下游业务 RPC 客户端。
package svc

import (
	"time"

	"github.com/zeromicro/go-zero/zrpc"

	"github.com/charliswen/trade_go/app/channel/rpc/channel"
	"github.com/charliswen/trade_go/app/ledger/rpc/ledger"
	"github.com/charliswen/trade_go/app/merchant/rpc/merchant"
	"github.com/charliswen/trade_go/app/notify/rpc/notify"
	"github.com/charliswen/trade_go/app/payin/rpc/payin"
	"github.com/charliswen/trade_go/app/payout/rpc/payout"
	"github.com/charliswen/trade_go/app/portal/internal/config"
	"github.com/charliswen/trade_go/pkg/health"
)

// ServiceContext 保存 portal 全局共享依赖。
type ServiceContext struct {
	Config      config.Config
	HealthProbe *health.Probe
	MerchantRpc merchant.Merchant
	ChannelRpc  channel.Channel
	LedgerRpc   ledger.Ledger
	PayinRpc    payin.Payin
	PayoutRpc   payout.Payout
	NotifyRpc   notify.Notify
}

// NewServiceContext 初始化 portal 服务上下文。
func NewServiceContext(c config.Config) *ServiceContext {
	return &ServiceContext{
		Config:      c,
		HealthProbe: health.NewProbe(c.Name, 2*time.Second),
		MerchantRpc: merchant.NewMerchant(zrpc.MustNewClient(c.MerchantRpc)),
		ChannelRpc:  channel.NewChannel(zrpc.MustNewClient(c.ChannelRpc)),
		LedgerRpc:   ledger.NewLedger(zrpc.MustNewClient(c.LedgerRpc)),
		PayinRpc:    payin.NewPayin(zrpc.MustNewClient(c.PayinRpc)),
		PayoutRpc:   payout.NewPayout(zrpc.MustNewClient(c.PayoutRpc)),
		NotifyRpc:   notify.NewNotify(zrpc.MustNewClient(c.NotifyRpc)),
	}
}
