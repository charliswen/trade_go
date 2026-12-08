// Package svc 组装 webhook 边缘服务所需的健康探针与下游 RPC 客户端。
package svc

import (
	"time"

	"github.com/zeromicro/go-zero/zrpc"

	"trade_go/app/channel/rpc/channel"
	"trade_go/app/im/rpc/im"
	"trade_go/app/payin/rpc/payin"
	"trade_go/app/payout/rpc/payout"
	"trade_go/app/webhook/internal/config"
	"trade_go/pkg/health"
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

// NewServiceContext 初始化 webhook 服务上下文并注册下游 RPC 连接就绪探针。
func NewServiceContext(c config.Config) *ServiceContext {
	channelZRPC := zrpc.MustNewClient(c.ChannelRpc)
	payinZRPC := zrpc.MustNewClient(c.PayinRpc)
	payoutZRPC := zrpc.MustNewClient(c.PayoutRpc)
	imZRPC := zrpc.MustNewClient(c.ImRpc)

	probe := health.NewProbe(c.Name, 2*time.Second)
	probe.Register("channel_rpc", health.ZRPCClientChecker("channel_rpc", channelZRPC))
	probe.Register("payin_rpc", health.ZRPCClientChecker("payin_rpc", payinZRPC))
	probe.Register("payout_rpc", health.ZRPCClientChecker("payout_rpc", payoutZRPC))
	probe.Register("im_rpc", health.ZRPCClientChecker("im_rpc", imZRPC))

	return &ServiceContext{
		Config:      c,
		HealthProbe: probe,
		ChannelRpc:  channel.NewChannel(channelZRPC),
		PayinRpc:    payin.NewPayin(payinZRPC),
		PayoutRpc:   payout.NewPayout(payoutZRPC),
		ImRpc:       im.NewIm(imZRPC),
	}
}
