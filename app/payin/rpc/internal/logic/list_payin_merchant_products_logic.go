package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
)

// ListPayinMerchantProductsLogic 查询商户代收开通产品及限额列表。
type ListPayinMerchantProductsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayinMerchantProductsLogic 创建商户代收产品查询处理器。
func NewListPayinMerchantProductsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinMerchantProductsLogic {
	return &ListPayinMerchantProductsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayinMerchantProducts 按商户/应用/状态查询 t_payin_merchant_product。
func (l *ListPayinMerchantProductsLogic) ListPayinMerchantProducts(in *pb.ListPayinMerchantProductsReq) (*pb.ListPayinMerchantProductsResp, error) {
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
	var rows []model.TPayinMerchantProduct
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`merchant_id`,`app_id`,`method_code`,`country_code`,`currency`,`min_amount`,`max_amount`,`daily_limit`,`pay_info_enabled`,`api_version`,`status`,`remark`,`created_at`,`updated_at` FROM `t_payin_merchant_product` "+where+" ORDER BY `id` DESC LIMIT 200",
		args...,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "list payin merchant products: %v", err)
	}
	items := make([]*pb.PayinMerchantProductInfo, 0, len(rows))
	for i := range rows {
		items = append(items, merchantProductToPB(&rows[i]))
	}
	return &pb.ListPayinMerchantProductsResp{Items: items}, nil
}
