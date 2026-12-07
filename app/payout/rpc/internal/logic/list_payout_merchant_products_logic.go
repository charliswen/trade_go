package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// ListPayoutMerchantProductsLogic 查询商户代付开通产品列表。
type ListPayoutMerchantProductsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutMerchantProductsLogic 创建代付产品查询处理器。
func NewListPayoutMerchantProductsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutMerchantProductsLogic {
	return &ListPayoutMerchantProductsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutMerchantProducts 查询 t_payout_merchant_product。
func (l *ListPayoutMerchantProductsLogic) ListPayoutMerchantProducts(in *pb.ListPayoutMerchantProductsReq) (*pb.ListPayoutMerchantProductsResp, error) {
	var conds []string
	var args []any
	if in.MerchantId > 0 {
		conds = append(conds, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	if in.AppId > 0 {
		conds = append(conds, "`app_id` = ?")
		args = append(args, in.AppId)
	}
	if in.Status > 0 {
		conds = append(conds, "`status` = ?")
		args = append(args, in.Status)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	var rows []model.TPayoutMerchantProduct
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`merchant_id`,`app_id`,`method_code`,`country_code`,`currency`,`min_amount`,`max_amount`,`daily_limit`,`status`,`remark`,`created_at`,`updated_at` FROM `t_payout_merchant_product` "+where+" ORDER BY `id` DESC LIMIT 200",
		args...,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "list payout merchant products: %v", err)
	}
	items := make([]*pb.PayoutMerchantProductInfo, 0, len(rows))
	for i := range rows {
		items = append(items, productToPB(&rows[i]))
	}
	return &pb.ListPayoutMerchantProductsResp{Items: items}, nil
}
