package logic

import (
	"context"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payout/model"
	"github.com/charliswen/trade_go/app/payout/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payout/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

// ListPayoutMerchantProductsLogic 负责查询商户已开通的代付支付方式及限额配置列表。
type ListPayoutMerchantProductsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutMerchantProductsLogic 创建代付商户产品列表查询处理器。
func NewListPayoutMerchantProductsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutMerchantProductsLogic {
	return &ListPayoutMerchantProductsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutMerchantProducts 按商户、应用、支付方式、国家、币种与状态筛选代付产品限额。
func (l *ListPayoutMerchantProductsLogic) ListPayoutMerchantProducts(in *pb.ListPayoutMerchantProductsReq) (*pb.ListPayoutMerchantProductsResp, error) {
	where := sq.And{}
	if in.MerchantId > 0 {
		where = append(where, sq.Eq{"`merchant_id`": in.MerchantId})
	}
	if in.AppId > 0 {
		where = append(where, sq.Eq{"`app_id`": in.AppId})
	}
	if m := strings.ToUpper(strings.TrimSpace(in.MethodCode)); m != "" {
		where = append(where, sq.Eq{"`method_code`": m})
	}
	if cc := strings.ToUpper(strings.TrimSpace(in.CountryCode)); cc != "" {
		where = append(where, sq.Eq{"`country_code`": cc})
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		where = append(where, sq.Eq{"`currency`": ccy})
	}
	if in.Status > 0 {
		where = append(where, sq.Eq{"`status`": in.Status})
	}

	sqlStr, args, err := dbx.Builder().
		Select(
			"`id`", "`merchant_id`", "`app_id`", "`method_code`", "`country_code`", "`currency`",
			"`min_amount`", "`max_amount`", "`daily_limit`", "`status`", "`remark`", "`created_at`", "`updated_at`",
		).
		From("`t_payout_merchant_product`").
		Where(where).
		OrderBy("`app_id` ASC", "`currency` ASC", "`method_code` ASC", "`id` DESC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build payout merchant products query failed: %v", err)
	}

	var rows []model.TPayoutMerchantProduct
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payout merchant products failed: %v", err)
	}

	items := make([]*pb.PayoutMerchantProductInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toPayoutMerchantProductInfo(&rows[i]))
	}
	return &pb.ListPayoutMerchantProductsResp{Items: items}, nil
}
