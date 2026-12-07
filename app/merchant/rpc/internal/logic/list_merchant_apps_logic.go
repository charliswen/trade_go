package logic

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

// ListMerchantAppsLogic 负责查询商户应用与独立站列表。
type ListMerchantAppsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListMerchantAppsLogic 创建商户应用列表查询逻辑处理器。
func NewListMerchantAppsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListMerchantAppsLogic {
	return &ListMerchantAppsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListMerchantApps 按商户 ID 与可选状态查询应用/站点列表。
func (l *ListMerchantAppsLogic) ListMerchantApps(in *pb.ListMerchantAppsReq) (*pb.ListMerchantAppsResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}

	cond := sq.And{sq.Eq{"merchant_id": in.MerchantId}}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}

	sqlStr, args, err := dbx.Builder().
		Select("`id`", "`merchant_id`", "`app_no`", "`app_name`", "`app_type`",
			"`domain`", "`mcc`", "`billing_descriptor`", "`status`", "`remark`", "`created_at`", "`updated_at`").
		From("`t_merchant_app`").
		Where(cond).
		OrderBy("`id` ASC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build merchant apps query failed: %v", err)
	}

	var rows []model.TMerchantApp
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query merchant apps failed: %v", err)
	}

	items := make([]*pb.MerchantAppInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toMerchantAppInfo(&rows[i]))
	}
	return &pb.ListMerchantAppsResp{Items: items}, nil
}
