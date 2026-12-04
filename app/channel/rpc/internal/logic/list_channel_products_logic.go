package logic

import (
	"context"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// ListChannelProductsLogic 查询通道开通产品列表（支持查看同一通道/MID 下同支付方式的多档位限额产品）。
type ListChannelProductsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListChannelProductsLogic 创建通道产品查询处理器。
func NewListChannelProductsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelProductsLogic {
	return &ListChannelProductsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChannelProducts 按通道、子商户、业务类型、支付方式、国家与币种筛选产品档位列表。
func (l *ListChannelProductsLogic) ListChannelProducts(in *pb.ListChannelProductsReq) (*pb.ListChannelProductsResp, error) {
	where := sq.And{}
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		where = append(where, sq.Eq{"channel_code": ch})
	}
	if acc := strings.TrimSpace(in.AccountCode); acc != "" {
		where = append(where, sq.Eq{"account_code": acc})
	}
	if in.BizType > 0 {
		where = append(where, sq.Eq{"biz_type": in.BizType})
	}
	if m := strings.ToUpper(strings.TrimSpace(in.MethodCode)); m != "" {
		where = append(where, sq.Eq{"method_code": m})
	}
	if country := strings.ToUpper(strings.TrimSpace(in.CountryCode)); country != "" {
		where = append(where, sq.Or{sq.Eq{"country_code": country}, sq.Eq{"country_code": ""}})
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		where = append(where, sq.Eq{"currency": ccy})
	}
	if in.Status > 0 {
		where = append(where, sq.Eq{"status": in.Status})
	}

	sqlStr, args, err := sq.Select(
		"`id`", "`product_code`", "`product_name`", "`channel_id`", "`channel_code`",
		"`channel_account_id`", "`account_code`", "`biz_type`", "`method_code`",
		"`country_code`", "`currency`", "`channel_method_code`", "`integration_mode`",
		"`defer_pay`", "`min_amount`", "`max_amount`", "`fixed_amounts`",
		"`support_3ds`", "`support_preauth`", "`support_refund`", "`settle_days`",
		"`priority`", "`status`", "`remark`", "`created_at`", "`updated_at`",
	).From("`t_channel_product`").
		Where(where).
		OrderBy("`priority` ASC", "`id` ASC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build product query failed: %v", err)
	}

	var rows []model.TChannelProduct
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query channel products failed: %v", err)
	}

	items := make([]*pb.ChannelProductInfo, 0, len(rows))
	for i := range rows {
		items = append(items, buildChannelProductInfo(&rows[i]))
	}
	return &pb.ListChannelProductsResp{Items: items}, nil
}
