// Package svc 组装 gateway 运行所需的健康探针、分布式防重放 Nonce 存储、代收/代付独立鉴权中间件与下游交易 RPC 客户端。
package svc

import (
	"context"
	"fmt"
	"net/http"
	"strings"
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
	"trade_go/pkg/redisx"
)

// ServiceContext 保存 gateway 共享的健康探针、分布式 Redis 客户端、代收/代付隔离鉴权中间件及 RPC 客户端实例。
type ServiceContext struct {
	Config      config.Config
	HealthProbe *health.Probe
	RedisClient *redisx.Client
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

	var redisCli *redisx.Client
	var nonceStore auth.NonceStore
	if len(c.Redis.Addrs) > 0 {
		addrs := make([]string, 0, len(c.Redis.Addrs))
		for _, a := range c.Redis.Addrs {
			if t := strings.TrimSpace(a); t != "" {
				addrs = append(addrs, t)
			}
		}
		if len(addrs) > 0 {
			redisCli = redisx.NewClient(addrs, c.Redis.Password)
			nonceStore = &redisNonceStore{client: redisCli}
		}
	}

	env := c.Auth.Env
	if env != 1 && env != 2 {
		env = 2 // 默认生产环境（2: Production）
	}
	authOpts := auth.Options{
		Enabled:      c.Auth.Enabled,
		MaxClockSkew: time.Duration(c.Auth.MaxSkewSeconds) * time.Second,
		NonceStore:   nonceStore,
	}
	provider := &rpcCredentialProvider{
		env:         env,
		merchantRpc: merchantCli,
		payinRpc:    payinCli,
		payoutRpc:   payoutCli,
	}

	return &ServiceContext{
		Config:      c,
		HealthProbe: health.NewProbe(c.Name, 2*time.Second),
		RedisClient: redisCli,
		MerchantRpc: merchantCli,
		PayinRpc:    payinCli,
		PayoutRpc:   payoutCli,
		PayinAuth:   auth.NewMiddleware(auth.ScopePayin, provider, authOpts),
		PayoutAuth:  auth.NewMiddleware(auth.ScopePayout, provider, authOpts),
	}
}

// redisNonceStore 基于 pkg/redisx.TryAcquireOnce 实现跨网关多实例共享的原子 Nonce 防重放存储。
type redisNonceStore struct {
	client *redisx.Client
}

func (s *redisNonceStore) TryAcquire(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	return s.client.TryAcquireOnce(ctx, "gw:nonce:"+key, ttl)
}

// rpcCredentialProvider 为 gateway 隔离凭据提供者：
// 先调用 merchant-rpc.VerifyMerchantAccess 校验商户状态、业务开关与分组/代理链；
// 再严格按 scope 分别调用 payin-rpc.ResolvePayinAPIAuth 或 payout-rpc.ResolvePayoutAPIAuth 加载隔离的 IP 白名单与多密钥轮换集合。
type rpcCredentialProvider struct {
	env         int32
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

	switch scope {
	case auth.ScopePayin:
		authResp, err := p.payinRpc.ResolvePayinAPIAuth(ctx, &payinpb.ResolvePayinAPIAuthReq{
			MerchantId: out.MerchantID,
			AppId:      appID,
			Env:        p.env,
		})
		if err != nil {
			return nil, err
		}
		out.IPWhitelist = authResp.IpWhitelist
		for _, k := range authResp.Keys {
			if k == nil {
				continue
			}
			out.Keys = append(out.Keys, auth.AuthKeyMaterial{
				KeyNo:        k.KeyNo,
				SignAlg:      k.SignAlg,
				PublicKeyPEM: k.PublicKey,
				HMACSecret:   k.HmacSecret,
			})
		}
	case auth.ScopePayout:
		authResp, err := p.payoutRpc.ResolvePayoutAPIAuth(ctx, &payoutpb.ResolvePayoutAPIAuthReq{
			MerchantId: out.MerchantID,
			AppId:      appID,
			Env:        p.env,
		})
		if err != nil {
			return nil, err
		}
		out.IPWhitelist = authResp.IpWhitelist
		for _, k := range authResp.Keys {
			if k == nil {
				continue
			}
			out.Keys = append(out.Keys, auth.AuthKeyMaterial{
				KeyNo:        k.KeyNo,
				SignAlg:      k.SignAlg,
				PublicKeyPEM: k.PublicKey,
				HMACSecret:   k.HmacSecret,
			})
		}
	default:
		return nil, fmt.Errorf("gateway: unsupported auth scope %d", scope)
	}

	if len(out.Keys) > 0 {
		out.SignAlg = out.Keys[0].SignAlg
		out.PublicKeyPEM = out.Keys[0].PublicKeyPEM
		out.HMACSecret = out.Keys[0].HMACSecret
	}
	return out, nil
}
