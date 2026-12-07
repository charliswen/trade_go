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

// ListPayoutMerchantWebhooksLogic 负责查询代付异步回调地址配置列表。
type ListPayoutMerchantWebhooksLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutMerchantWebhooksLogic 创建代付 Webhook 列表查询处理器。
func NewListPayoutMerchantWebhooksLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutMerchantWebhooksLogic {
	return &ListPayoutMerchantWebhooksLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutMerchantWebhooks 按商户、应用与状态筛选代付回调配置。
func (l *ListPayoutMerchantWebhooksLogic) ListPayoutMerchantWebhooks(in *pb.ListPayoutMerchantWebhooksReq) (*pb.ListPayoutMerchantWebhooksResp, error) {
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
		Select("`id`", "`merchant_id`", "`app_id`", "`notify_url`", "`subscribe_events`", "`status`", "`verify_status`", "`last_verified_at`", "`updated_by`", "`created_at`", "`updated_at`").
		From("`t_payout_merchant_webhook`").
		Where(where).
		OrderBy("`app_id` ASC", "`id` DESC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build payout webhooks query failed: %v", err)
	}

	var rows []model.TPayoutMerchantWebhook
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payout webhooks failed: %v", err)
	}

	items := make([]*pb.PayoutMerchantWebhookInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toPayoutMerchantWebhookInfo(&rows[i]))
	}
	return &pb.ListPayoutMerchantWebhooksResp{Items: items}, nil
}
