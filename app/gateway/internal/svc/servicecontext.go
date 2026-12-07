// Package svc 组装 gateway 运行所需的健康探针、代收/代付独立鉴权中间件与下游交易 RPC 客户端。
package svc

import (
	"context"
	"net/http"
	"time"

	"github.com/zeromicro/go-zero/zrpc"

	"trade_go/app/gateway/auth"
	"trade_go/app/gateway/internal/config"
	"trade_go/app/merchant/rpc/merchant"
	merchantpb "trade_go/app/merchant/rpc/pb"
	"trade_go/app/payin/rpc/payin"
	payinpb "trade_go/app/payin/rpc/pb"
	"trade_go/app/payout/rpc/payout"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/health"
)

// ServiceContext 保存 gateway 共享的健康探针、代收/代付隔离鉴权中间件及 RPC 客户端实例。
type ServiceContext struct {
	Config      config.Config
	HealthProbe *health.Probe
	MerchantRpc merchant.Merchant
	PayinRpc    payin.Payin
	PayoutRpc   payout.Payout
	PayinAuth   func(http.HandlerFunc) http.HandlerFunc // 代收专属鉴权中间件（绝不与代付共用密钥/白名单）
	PayoutAuth  func(http.HandlerFunc) http.HandlerFunc // 代付专属鉴权中间件（绝不与代收共用密钥/白名单）
}

// NewServiceContext 初始化 gateway 服务上下文并装配代收/代付两套独立 OpenAPI 鉴权中间件。
func NewServiceContext(c config.Config) *ServiceContext {
	merchantCli := merchant.NewMerchant(zrpc.MustNewClient(c.MerchantRpc))
	payinCli := payin.NewPayin(zrpc.MustNewClient(c.PayinRpc))
	payoutCli := payout.NewPayout(zrpc.MustNewClient(c.PayoutRpc))

	authOpts := auth.Options{
		Enabled:      c.Auth.Enabled,
		MaxClockSkew: time.Duration(c.Auth.MaxSkewSeconds) * time.Second,
	}
	provider := &rpcCredentialProvider{
		merchantRpc: merchantCli,
		payinRpc:    payinCli,
		payoutRpc:   payoutCli,
	}

	return &ServiceContext{
		Config:      c,
		HealthProbe: health.NewProbe(c.Name, 2*time.Second),
		MerchantRpc: merchantCli,
		PayinRpc:    payinCli,
		PayoutRpc:   payoutCli,
		PayinAuth:   auth.NewMiddleware(auth.ScopePayin, provider, authOpts),
		PayoutAuth:  auth.NewMiddleware(auth.ScopePayout, provider, authOpts),
	}
}

// rpcCredentialProvider 为 gateway 默认凭据提供者：
//   - 先调用 merchant-rpc.VerifyMerchantAccess 校验商户状态、业务开关与分组/代理链；
//   - 再按 BizScope 物理隔离拉取专属密钥与白名单：代收调 payin-rpc，代付调 payout-rpc，严禁跨业务混用。
type rpcCredentialProvider struct {
	merchantRpc merchant.Merchant
	payinRpc    payin.Payin
	payoutRpc   payout.Payout
}

func (p *rpcCredentialProvider) LoadMerchantAPIAuth(ctx context.Context, scope auth.BizScope, merchantNo string, appID uint64) (*auth.MerchantAPIAuth, error) {
	resp, err := p.merchantRpc.VerifyMerchantAccess(ctx, &merchantpb.VerifyMerchantAccessReq{
		MerchantNo: merchantNo,
		AppId:      appID,
		BizType:    int32(scope),
	})
	if err != nil {
		return nil, err
	}
	out := &auth.MerchantAPIAuth{
		MerchantNo: merchantNo,
		AppID:      appID,
		Allowed:    resp.Allowed,
		DenyReason: resp.DenyReason,
		GroupIDs:   resp.GroupIds,
		AgentChain: resp.AgentChain,
	}
	if resp.Merchant != nil {
		out.MerchantID = resp.Merchant.Id
		out.MerchantNo = resp.Merchant.MerchantNo
	}
	if !out.Allowed || out.MerchantID == 0 {
		return out, nil
	}

	// 按业务域物理隔离加载专属密钥与 IP 白名单
	switch scope {
	case auth.ScopePayin:
		if p.payinRpc != nil {
			authResp, err := p.payinRpc.GetMerchantPayinAuth(ctx, &payinpb.GetMerchantPayinAuthReq{
				MerchantId: out.MerchantID,
				AppId:      appID,
			})
			if err != nil {
				return nil, err
			}
			if authResp != nil {
				out.IPWhitelist = authResp.IpWhitelist
				out.SignAlg = authResp.SignAlg
				out.PublicKeyPEM = authResp.PublicKeyPem
				out.HMACSecret = authResp.HmacSecret
			}
		}
	case auth.ScopePayout:
		if p.payoutRpc != nil {
			authResp, err := p.payoutRpc.GetMerchantPayoutAuth(ctx, &payoutpb.GetMerchantPayoutAuthReq{
				MerchantId: out.MerchantID,
				AppId:      appID,
			})
			if err != nil {
				return nil, err
			}
			if authResp != nil {
				out.IPWhitelist = authResp.IpWhitelist
				out.SignAlg = authResp.SignAlg
				out.PublicKeyPEM = authResp.PublicKeyPem
				out.HMACSecret = authResp.HmacSecret
			}
		}
	}
	return out, nil
}
