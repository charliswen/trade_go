package logic

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payin/model"
	"github.com/charliswen/trade_go/app/payin/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payin/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

// ListPayinMerchantIPsLogic 负责查询代收 API 调用 IP 白名单列表。
type ListPayinMerchantIPsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayinMerchantIPsLogic 创建代收 API IP 白名单列表查询处理器。
func NewListPayinMerchantIPsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinMerchantIPsLogic {
	return &ListPayinMerchantIPsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayinMerchantIPs 按商户、应用与启停状态筛选代收 API IP 白名单规则。
func (l *ListPayinMerchantIPsLogic) ListPayinMerchantIPs(in *pb.ListPayinMerchantIPsReq) (*pb.ListPayinMerchantIPsResp, error) {
	where := sq.And{}
	if in.MerchantId > 0 {
		where = append(where, sq.Eq{"`merchant_id`": in.MerchantId})
	}
	if in.AppId > 0 {
		where = append(where, sq.Eq{"`app_id`": in.AppId})
	}
	if in.Status > 0 {
		where = append(where, sq.Eq{"`status`": in.Status})
	}

	sqlStr, args, err := dbx.Builder().
		Select("`id`", "`merchant_id`", "`app_id`", "`ip_addr`", "`status`", "`remark`", "`created_by`", "`updated_by`", "`created_at`", "`updated_at`").
		From("`t_payin_merchant_ip`").
		Where(where).
		OrderBy("`id` DESC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build payin merchant ips query failed: %v", err)
	}

	var rows []model.TPayinMerchantIp
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payin merchant ips failed: %v", err)
	}

	items := make([]*pb.PayinMerchantIPInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toPayinMerchantIPInfo(&rows[i]))
	}
	return &pb.ListPayinMerchantIPsResp{Items: items}, nil
}
