// Package svc 组装 gateway 运行所需的健康探针与下游交易 RPC 客户端。
package svc

import (
	"time"

	"github.com/zeromicro/go-zero/zrpc"

	"github.com/charliswen/trade_go/app/gateway/internal/config"
	"github.com/charliswen/trade_go/app/merchant/rpc/merchant"
	"github.com/charliswen/trade_go/app/payin/rpc/payin"
	"github.com/charliswen/trade_go/app/payout/rpc/payout"
	"github.com/charliswen/trade_go/pkg/health"
)

// ServiceContext 保存 gateway 共享的健康探针及 RPC 客户端实例。
type ServiceContext struct {
	Config      config.Config
	HealthProbe *health.Probe
	MerchantRpc merchant.Merchant
	PayinRpc    payin.Payin
	PayoutRpc   payout.Payout
}

// NewServiceContext 初始化 gateway 服务上下文。
func NewServiceContext(c config.Config) *ServiceContext {
	return &ServiceContext{
		Config:      c,
		HealthProbe: health.NewProbe(c.Name, 2*time.Second),
		MerchantRpc: merchant.NewMerchant(zrpc.MustNewClient(c.MerchantRpc)),
		PayinRpc:    payin.NewPayin(zrpc.MustNewClient(c.PayinRpc)),
		PayoutRpc:   payout.NewPayout(zrpc.MustNewClient(c.PayoutRpc)),
	}
}
