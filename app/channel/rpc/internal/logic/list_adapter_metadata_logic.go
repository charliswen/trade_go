package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// ListAdapterMetadataLogic 返回进程内所有已注册上游适配器的能力矩阵、配置表单 Schema 与交易方式清单，
// 供管理后台前端在新建/编辑通道时动态渲染专属配置项表单。
type ListAdapterMetadataLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListAdapterMetadataLogic 创建适配器元数据列表查询处理器。
func NewListAdapterMetadataLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListAdapterMetadataLogic {
	return &ListAdapterMetadataLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListAdapterMetadata 按适配器编码升序返回全部已注册上游通道的静态元数据与表单定义。
func (l *ListAdapterMetadataLogic) ListAdapterMetadata(_ *pb.ListAdapterMetadataReq) (*pb.ListAdapterMetadataResp, error) {
	if l.svcCtx == nil || l.svcCtx.Adapters == nil {
		return &pb.ListAdapterMetadataResp{}, nil
	}
	metas := l.svcCtx.Adapters.ListMetadata()
	items := make([]*pb.AdapterMetadataInfo, 0, len(metas))
	for _, m := range metas {
		items = append(items, buildAdapterMetadataInfo(m))
	}
	return &pb.ListAdapterMetadataResp{Items: items}, nil
}

// buildAdapterMetadataInfo 将适配器领域元数据转换为 RPC 传输结构（含配置分组与每种交易方式支持的国家/币种）。
func buildAdapterMetadataInfo(m adapter.ChannelMetadata) *pb.AdapterMetadataInfo {
	schema := make([]*pb.ConfigFieldSpec, 0, len(m.ConfigSchema))
	for _, f := range m.ConfigSchema {
		grp := string(f.Group)
		if grp == "" {
			grp = string(adapter.ConfigGroupCommon)
		}
		schema = append(schema, &pb.ConfigFieldSpec{
			Key:          f.Key,
			Name:         f.Name,
			FieldType:    string(f.FieldType),
			Required:     f.Required,
			Secret:       f.Secret,
			Display:      f.Display,
			DefaultValue: f.DefaultValue,
			Description:  f.Description,
			Group:        grp,
		})
	}
	ways := make([]*pb.TradeWaySpec, 0, len(m.TradeWays))
	for _, w := range m.TradeWays {
		ways = append(ways, &pb.TradeWaySpec{
			BizType:             int32(w.BizType),
			MethodCode:          w.MethodCode,
			Name:                w.Name,
			DisplayName:         w.DisplayName,
			RequiresClaimLink:   w.RequiresClaimLink,
			SupportedCountries:  w.SupportedCountries,
			SupportedCurrencies: w.SupportedCurrencies,
		})
	}
	return &pb.AdapterMetadataInfo{
		Code:        m.Code,
		Name:        m.Name,
		ChannelType: string(m.ChannelType),
		Description: m.Description,
		Capabilities: &pb.ChannelCapabilities{
			SupportsPayin:         m.Capabilities.SupportsPayin,
			SupportsPayout:        m.Capabilities.SupportsPayout,
			SupportsPayoutCancel:  m.Capabilities.SupportsPayoutCancel,
			SupportsPayoutReceipt: m.Capabilities.SupportsPayoutReceipt,
			SupportsRefund:        m.Capabilities.SupportsRefund,
			SupportsPreauth:       m.Capabilities.SupportsPreauth,
			SupportsPartialPayin:  m.Capabilities.SupportsPartialPayin,
			SupportsOverpaid:      m.Capabilities.SupportsOverpaid,
			SupportsPartialPayout: m.Capabilities.SupportsPartialPayout,
			SupportsBalance:       m.Capabilities.SupportsBalance,
			SupportsReconcile:     m.Capabilities.SupportsReconcile,
		},
		SupportedMethods:    m.SupportedMethods,
		SupportedCurrencies: m.SupportedCurrencies,
		SupportedCountries:  m.SupportedCountries,
		ConfigSchema:        schema,
		TradeWays:           ways,
	}
}
