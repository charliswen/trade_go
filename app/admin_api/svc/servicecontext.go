// Package svc 组装 admin_api 运行所需的依赖上下文，包括网关验签器、platform_admin 内部客户端、健康探针及全部 9 个业务 RPC 客户端。
package svc

import (
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/zrpc"

	"trade_go/app/admin_api/config"
	"trade_go/app/analytics/rpc/analytics"
	"trade_go/app/channel/rpc/channel"
	"trade_go/app/im/rpc/im"
	"trade_go/app/ledger/rpc/ledger"
	"trade_go/app/merchant/rpc/merchant"
	"trade_go/app/notify/rpc/notify"
	"trade_go/app/ops/rpc/ops"
	"trade_go/app/payin/rpc/payin"
	"trade_go/app/payout/rpc/payout"
	"trade_go/app/risk/rpc/risk"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/health"
	"trade_go/pkg/platformclient"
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
	OpsRpc         ops.Ops
}

// ValidateSecurityConfig 在生产模式（Mode == "pro"）下强校验网关验签密钥与内部平台调用密钥，
// 拒绝空配置、不足 32 字节弱密钥以及开发占位串（dev-only / change-me），防止带默认密钥上线。
func ValidateSecurityConfig(c config.Config) error {
	if !strings.EqualFold(strings.TrimSpace(c.Mode), "pro") {
		return nil
	}
	if len(c.GatewayAuth.SigningKeys) == 0 {
		return fmt.Errorf("admin_api: GatewayAuth.SigningKeys is required in pro mode")
	}
	for ver, secret := range c.GatewayAuth.SigningKeys {
		if err := validateProSecret("GatewayAuth.SigningKeys["+ver+"]", secret); err != nil {
			return err
		}
	}
	if c.PlatformInternal.Enabled {
		if err := validateProSecret("PlatformInternal.SigningKey", c.PlatformInternal.SigningKey); err != nil {
			return err
		}
	}
	return nil
}

func validateProSecret(field, secret string) error {
	s := strings.TrimSpace(secret)
	if len(s) < 32 {
		return fmt.Errorf("admin_api: %s must be at least 32 bytes in pro mode", field)
	}
	lower := strings.ToLower(s)
	if strings.Contains(lower, "dev-only") || strings.Contains(lower, "change-me") || strings.Contains(lower, "change_me") {
		return fmt.Errorf("admin_api: %s must not use a development placeholder in pro mode", field)
	}
	return nil
}

// NewServiceContext 根据配置初始化 admin_api 服务上下文与所有下游 RPC 连接。
func NewServiceContext(c config.Config) *ServiceContext {
	if err := ValidateSecurityConfig(c); err != nil {
		panic(err)
	}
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

	merchantZRPC := zrpc.MustNewClient(c.MerchantRpc)
	channelZRPC := zrpc.MustNewClient(c.ChannelRpc)
	ledgerZRPC := zrpc.MustNewClient(c.LedgerRpc)
	payinZRPC := zrpc.MustNewClient(c.PayinRpc)
	payoutZRPC := zrpc.MustNewClient(c.PayoutRpc)
	riskZRPC := zrpc.MustNewClient(c.RiskRpc)
	notifyZRPC := zrpc.MustNewClient(c.NotifyRpc)
	imZRPC := zrpc.MustNewClient(c.ImRpc)
	analyticsZRPC := zrpc.MustNewClient(c.AnalyticsRpc)
	opsZRPC := zrpc.MustNewClient(c.OpsRpc)

	probe := health.NewProbe(c.Name, 2*time.Second)
	probe.RegisterOptional("merchant_rpc", health.ZRPCClientChecker("merchant_rpc", merchantZRPC))
	probe.RegisterOptional("channel_rpc", health.ZRPCClientChecker("channel_rpc", channelZRPC))
	probe.RegisterOptional("ledger_rpc", health.ZRPCClientChecker("ledger_rpc", ledgerZRPC))
	probe.RegisterOptional("payin_rpc", health.ZRPCClientChecker("payin_rpc", payinZRPC))
	probe.RegisterOptional("payout_rpc", health.ZRPCClientChecker("payout_rpc", payoutZRPC))
	probe.RegisterOptional("risk_rpc", health.ZRPCClientChecker("risk_rpc", riskZRPC))
	probe.RegisterOptional("notify_rpc", health.ZRPCClientChecker("notify_rpc", notifyZRPC))
	probe.RegisterOptional("im_rpc", health.ZRPCClientChecker("im_rpc", imZRPC))
	probe.RegisterOptional("analytics_rpc", health.ZRPCClientChecker("analytics_rpc", analyticsZRPC))
	probe.RegisterOptional("ops_rpc", health.ZRPCClientChecker("ops_rpc", opsZRPC))

	return &ServiceContext{
		Config:         c,
		GatewayAuth:    verifier,
		PlatformClient: pClient,
		HealthProbe:    probe,
		MerchantRpc:    merchant.NewMerchant(merchantZRPC),
		ChannelRpc:     channel.NewChannel(channelZRPC),
		LedgerRpc:      ledger.NewLedger(ledgerZRPC),
		PayinRpc:       payin.NewPayin(payinZRPC),
		PayoutRpc:      payout.NewPayout(payoutZRPC),
		RiskRpc:        risk.NewRisk(riskZRPC),
		NotifyRpc:      notify.NewNotify(notifyZRPC),
		ImRpc:          im.NewIm(imZRPC),
		AnalyticsRpc:   analytics.NewAnalytics(analyticsZRPC),
		OpsRpc:         ops.NewOps(opsZRPC),
	}
}
