// Package svc 组装 webhook 边缘服务所需的健康探针与下游 RPC 客户端。
package svc

import (
	"time"

	"github.com/zeromicro/go-zero/zrpc"

	"github.com/charliswen/trade_go/app/channel/rpc/channel"
	"github.com/charliswen/trade_go/app/im/rpc/im"
	"github.com/charliswen/trade_go/app/payin/rpc/payin"
	"github.com/charliswen/trade_go/app/payout/rpc/payout"
	"github.com/charliswen/trade_go/app/webhook/internal/config"
	"github.com/charliswen/trade_go/pkg/health"
)

// ServiceContext 保存 webhook 全局共享依赖。
type ServiceContext struct {
	Config      config.Config
	HealthProbe *health.Probe
	ChannelRpc  channel.Channel
	PayinRpc    payin.Payin
	PayoutRpc   payout.Payout
	ImRpc       im.Im
}

// NewServiceContext 初始化 webhook 服务上下文。
func NewServiceContext(c config.Config) *ServiceContext {
	return &ServiceContext{
		Config:      c,
		HealthProbe: health.NewProbe(c.Name, 2*time.Second),
		ChannelRpc:  channel.NewChannel(zrpc.MustNewClient(c.ChannelRpc)),
		PayinRpc:    payin.NewPayin(zrpc.MustNewClient(c.PayinRpc)),
		PayoutRpc:   payout.NewPayout(zrpc.MustNewClient(c.PayoutRpc)),
		ImRpc:       im.NewIm(zrpc.MustNewClient(c.ImRpc)),
	}
}
