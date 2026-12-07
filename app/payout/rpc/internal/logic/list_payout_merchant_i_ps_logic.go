package logic

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payout/model"
	"github.com/charliswen/trade_go/app/payout/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payout/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

// ListPayoutMerchantIPsLogic 负责查询代付 API 调用 IP 白名单列表。
type ListPayoutMerchantIPsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutMerchantIPsLogic 创建代付 API IP 白名单列表查询处理器。
func NewListPayoutMerchantIPsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutMerchantIPsLogic {
	return &ListPayoutMerchantIPsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutMerchantIPs 按商户、应用与启停状态筛选代付 API IP 白名单规则。
func (l *ListPayoutMerchantIPsLogic) ListPayoutMerchantIPs(in *pb.ListPayoutMerchantIPsReq) (*pb.ListPayoutMerchantIPsResp, error) {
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
		From("`t_payout_merchant_ip`").
		Where(where).
		OrderBy("`id` DESC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build payout merchant ips query failed: %v", err)
	}

	var rows []model.TPayoutMerchantIp
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payout merchant ips failed: %v", err)
	}

	items := make([]*pb.PayoutMerchantIPInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toPayoutMerchantIPInfo(&rows[i]))
	}
	return &pb.ListPayoutMerchantIPsResp{Items: items}, nil
}
