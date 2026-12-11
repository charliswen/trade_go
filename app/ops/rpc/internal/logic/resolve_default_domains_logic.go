package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ops/rpc/internal/svc"
	"trade_go/app/ops/rpc/pb"
)

// ResolveDefaultDomainsLogic 供 channel-rpc 等下游服务实时获取五类默认兜底域名。
type ResolveDefaultDomainsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewResolveDefaultDomainsLogic 创建默认兜底域名解析逻辑实例。
func NewResolveDefaultDomainsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ResolveDefaultDomainsLogic {
	return &ResolveDefaultDomainsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ResolveDefaultDomains 从热更新缓存中按「指定国家主域 -> 指定国家启用域 -> 全球主域 -> 全球启用域」解析五类域名。
func (l *ResolveDefaultDomainsLogic) ResolveDefaultDomains(in *pb.ResolveDefaultDomainsReq) (*pb.ResolveDefaultDomainsResp, error) {
	eff := l.svcCtx.OpsCache.ResolveDefaultDomains(l.ctx, in.GetCountryCode())
	return &pb.ResolveDefaultDomainsResp{
		CallbackDomain: eff.CallbackDomain,
		ReturnDomain:   eff.ReturnDomain,
		CheckoutDomain: eff.CheckoutDomain,
		GatewayDomain:  eff.GatewayDomain,
		LoginDomain:    eff.LoginDomain,
	}, nil
}
