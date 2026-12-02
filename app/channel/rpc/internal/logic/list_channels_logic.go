package logic

import (
	"context"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/conv"
	"github.com/charliswen/trade_go/pkg/dbx"
	"github.com/charliswen/trade_go/pkg/payutil"
)

// ListChannelsLogic 处理后台上游通道列表分页查询，支持按状态、国家、币种与关键词多维筛选。
type ListChannelsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListChannelsLogic 创建通道列表查询逻辑处理器。
func NewListChannelsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelsLogic {
	return &ListChannelsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChannels 支持按状态、支持国家、支持币种与关键词（通道编码/名称/适配器编码）分页检索通道档案。
// 国家与币种筛选采用 FIND_IN_SET 精确整词匹配并兼容 "*" / 空串（表示全球/全币种不限）。
func (l *ListChannelsLogic) ListChannels(in *pb.ListChannelsReq) (*pb.ListChannelsResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

	cond := sq.And{}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	if country := payutil.NormalizeCountryCode(in.CountryCode); country != "" {
		cond = append(cond, sq.Expr("(FIND_IN_SET(?, supported_countries) > 0 OR supported_countries = '*' OR supported_countries = '')", country))
	}
	if currency := payutil.NormalizeCurrencyCode(in.Currency); currency != "" {
		cond = append(cond, sq.Expr("(FIND_IN_SET(?, supported_currencies) > 0 OR supported_currencies = '*' OR supported_currencies = '')", currency))
	}
	if kw := strings.TrimSpace(in.Keyword); kw != "" {
		like := "%" + kw + "%"
		cond = append(cond, sq.Or{
			sq.Like{"channel_code": like},
			sq.Like{"channel_name": like},
			sq.Like{"adapter_code": like},
		})
	}

	countSQL, countArgs, err := dbx.Builder().Select("COUNT(*)").From("t_channel").Where(cond).ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build count sql failed: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count channels failed: %v", err)
	}
	if total == 0 {
		return &pb.ListChannelsResp{Total: 0}, nil
	}

	listSQL, listArgs, err := dbx.Builder().
		Select("id", "channel_code", "channel_name", "channel_type", "adapter_code",
			"supported_countries", "supported_currencies", "env",
			"api_base_url", "callback_domain", "callback_token", "return_domain", "checkout_domain",
			"webhook_ip_whitelist", "timeout_ms", "support_partial_auto_refund", "sync_order",
			"check_bill", "check_bill_time", "status", "remark", "created_at", "updated_at").
		From("t_channel").
		Where(cond).
		OrderBy("id DESC").
		Limit(size).
		Offset(offset).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build list sql failed: %v", err)
	}
	var rows []*model.TChannel
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list channels failed: %v", err)
	}

	items := make([]*pb.ChannelInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, l.toChannelInfo(r))
	}
	return &pb.ListChannelsResp{Total: total, Items: items}, nil
}

func (l *ListChannelsLogic) toChannelInfo(r *model.TChannel) *pb.ChannelInfo {
	return buildChannelInfo(l.svcCtx, r)
}

// buildChannelInfo 将 t_channel 数据行组装为标准 pb.ChannelInfo，并关联填充适配器能力开关。
func buildChannelInfo(svcCtx *svc.ServiceContext, r *model.TChannel) *pb.ChannelInfo {
	countries := conv.CSVToSlice(r.SupportedCountries)
	currencies := conv.CSVToSlice(r.SupportedCurrencies)
	primaryCountry := ""
	if len(countries) > 0 {
		primaryCountry = countries[0]
	}

	var supPayin, supPayout, supRefund bool
	if svcCtx != nil && svcCtx.Adapters != nil {
		if adp, ok := svcCtx.Adapters.Get(r.AdapterCode); ok {
			caps := adp.Metadata().Capabilities
			supPayin = caps.SupportsPayin
			supPayout = caps.SupportsPayout
			supRefund = caps.SupportsRefund
		}
	}

	return &pb.ChannelInfo{
		Id:                       uint64(r.Id),
		ChannelCode:              r.ChannelCode,
		ChannelName:              r.ChannelName,
		ChannelType:              int32(r.ChannelType),
		AdapterCode:              r.AdapterCode,
		CountryCode:              primaryCountry,
		CallbackDomain:           r.CallbackDomain,
		ReturnDomain:             r.ReturnDomain,
		SupportPayin:             supPayin,
		SupportPayout:            supPayout,
		SupportRefund:            supRefund,
		SupportPartialAutoRefund: r.SupportPartialAutoRefund == 1,
		Status:                   int32(r.Status),
		CreatedAt:                r.CreatedAt.UTC().Format(time.RFC3339),
		SupportedCountries:       countries,
		SupportedCurrencies:      currencies,
		Env:                      int32(r.Env),
		ApiBaseUrl:               r.ApiBaseUrl,
		CheckoutDomain:           r.CheckoutDomain,
		WebhookIpWhitelist:       r.WebhookIpWhitelist.String,
		TimeoutMs:                r.TimeoutMs,
		Remark:                   r.Remark,
	}
}
