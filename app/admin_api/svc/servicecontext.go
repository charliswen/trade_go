// Package svc 组装 admin_api 运行所需的依赖上下文，包括网关验签器、platform_admin 内部客户端、健康探针及全部 9 个业务 RPC 客户端。
package svc

import (
	"time"

	"github.com/zeromicro/go-zero/zrpc"

	"github.com/charliswen/trade_go/app/admin_api/config"
	"github.com/charliswen/trade_go/app/analytics/rpc/analytics"
	"github.com/charliswen/trade_go/app/channel/rpc/channel"
	"github.com/charliswen/trade_go/app/im/rpc/im"
	"github.com/charliswen/trade_go/app/ledger/rpc/ledger"
	"github.com/charliswen/trade_go/app/merchant/rpc/merchant"
	"github.com/charliswen/trade_go/app/notify/rpc/notify"
	"github.com/charliswen/trade_go/app/payin/rpc/payin"
	"github.com/charliswen/trade_go/app/payout/rpc/payout"
	"github.com/charliswen/trade_go/app/risk/rpc/risk"
	"github.com/charliswen/trade_go/pkg/adminauth"
	"github.com/charliswen/trade_go/pkg/health"
	"github.com/charliswen/trade_go/pkg/platformclient"
)

// ServiceContext 保存 admin_api 全局共享的客户端与基础组件实例。
type ServiceContext struct {
	Config         config.Config
	GatewayAuth    *adminauth.Verifier    // 入站网关签名验签器
	PlatformClient *platformclient.Client // platform_admin 内网客户端（未启用时为 nil）
	HealthProbe    *health.Probe          // /livez 与 /readyz 探针
	MerchantRpc    merchant.Merchant
	ChannelRpc     channel.Channel
	LedgerRpc      ledger.Ledger
	PayinRpc       payin.Payin
	PayoutRpc      payout.Payout
	RiskRpc        risk.Risk
	NotifyRpc      notify.Notify
	ImRpc          im.Im
	AnalyticsRpc   analytics.Analytics
}

// NewServiceContext 根据配置初始化 admin_api 服务上下文与所有下游 RPC 连接。
func NewServiceContext(c config.Config) *ServiceContext {
	keys := make(map[string][]byte, len(c.GatewayAuth.SigningKeys))
	for ver, secret := range c.GatewayAuth.SigningKeys {
		keys[ver] = []byte(secret)
	}

	verifier := adminauth.NewVerifier(adminauth.Config{
		ExpectedBizDomain: c.GatewayAuth.ExpectedBizDomain,
		SigningKeys:       keys,
		MaxClockSkew:      time.Duration(c.GatewayAuth.MaxClockSkewSeconds) * time.Second,
	})

	// 仅在显式开启 PlatformInternal 时初始化内网客户端
	var pClient *platformclient.Client
	if c.PlatformInternal.Enabled && c.PlatformInternal.BaseURL != "" {
		pClient = platformclient.NewClient(platformclient.Config{
			BaseURL:    c.PlatformInternal.BaseURL,
			Caller:     c.PlatformInternal.Caller,
			KeyVersion: c.PlatformInternal.KeyVersion,
			SigningKey: []byte(c.PlatformInternal.SigningKey),
			Timeout:    time.Duration(c.PlatformInternal.TimeoutMs) * time.Millisecond,
			CacheTTL:   time.Duration(c.PlatformInternal.AccountCacheTTLSeconds) * time.Second,
		})
	}

	probe := health.NewProbe(c.Name, 2*time.Second)

	return &ServiceContext{
		Config:         c,
		GatewayAuth:    verifier,
		PlatformClient: pClient,
		HealthProbe:    probe,
		MerchantRpc:    merchant.NewMerchant(zrpc.MustNewClient(c.MerchantRpc)),
		ChannelRpc:     channel.NewChannel(zrpc.MustNewClient(c.ChannelRpc)),
		LedgerRpc:      ledger.NewLedger(zrpc.MustNewClient(c.LedgerRpc)),
		PayinRpc:       payin.NewPayin(zrpc.MustNewClient(c.PayinRpc)),
		PayoutRpc:      payout.NewPayout(zrpc.MustNewClient(c.PayoutRpc)),
		RiskRpc:        risk.NewRisk(zrpc.MustNewClient(c.RiskRpc)),
		NotifyRpc:      notify.NewNotify(zrpc.MustNewClient(c.NotifyRpc)),
		ImRpc:          im.NewIm(zrpc.MustNewClient(c.ImRpc)),
		AnalyticsRpc:   analytics.NewAnalytics(zrpc.MustNewClient(c.AnalyticsRpc)),
	}
}
