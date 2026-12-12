// Package svc 组装 webhook 边缘服务所需的健康探针与下游 RPC 客户端。
package svc

import (
	"strings"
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
// PCI DSS [P0-0] 红线：Mode == "pro" 下不初始化 ImRpc 且关闭公网 /webhook/im/* 路由，解除强依赖。
func NewServiceContext(c config.Config) *ServiceContext {
	channelZRPC := zrpc.MustNewClient(c.ChannelRpc)
	payinZRPC := zrpc.MustNewClient(c.PayinRpc)
	payoutZRPC := zrpc.MustNewClient(c.PayoutRpc)

	probe := health.NewProbe(c.Name, 2*time.Second)
	probe.Register("channel_rpc", health.ZRPCClientChecker("channel_rpc", channelZRPC))
	probe.RegisterAlternative("trade_rpc", "payin_rpc", health.ZRPCClientChecker("payin_rpc", payinZRPC))
	probe.RegisterAlternative("trade_rpc", "payout_rpc", health.ZRPCClientChecker("payout_rpc", payoutZRPC))

	var imCli im.Im
	isPro := strings.EqualFold(strings.TrimSpace(c.Mode), "pro")
	hasImTarget := len(c.ImRpc.Endpoints) > 0 || strings.TrimSpace(c.ImRpc.Target) != "" || len(c.ImRpc.Etcd.Hosts) > 0
	if !isPro && hasImTarget {
		imZRPC := zrpc.MustNewClient(c.ImRpc)
		probe.RegisterOptional("im_rpc", health.ZRPCClientChecker("im_rpc", imZRPC))
		imCli = im.NewIm(imZRPC)
	}

	return &ServiceContext{
		Config:      c,
		HealthProbe: probe,
		ChannelRpc:  channel.NewChannel(channelZRPC),
		PayinRpc:    payin.NewPayin(payinZRPC),
		PayoutRpc:   payout.NewPayout(payoutZRPC),
		ImRpc:       imCli,
	}
}
