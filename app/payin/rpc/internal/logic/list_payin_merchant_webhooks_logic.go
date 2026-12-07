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

// ListPayinMerchantWebhooksLogic 负责查询代收异步回调及同步跳转地址配置列表。
type ListPayinMerchantWebhooksLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayinMerchantWebhooksLogic 创建代收 Webhook 列表查询处理器。
func NewListPayinMerchantWebhooksLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinMerchantWebhooksLogic {
	return &ListPayinMerchantWebhooksLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayinMerchantWebhooks 按商户、应用与状态筛选代收回调配置。
func (l *ListPayinMerchantWebhooksLogic) ListPayinMerchantWebhooks(in *pb.ListPayinMerchantWebhooksReq) (*pb.ListPayinMerchantWebhooksResp, error) {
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
		Select("`id`", "`merchant_id`", "`app_id`", "`notify_url`", "`return_url`", "`subscribe_events`", "`status`", "`verify_status`", "`last_verified_at`", "`updated_by`", "`created_at`", "`updated_at`").
		From("`t_payin_merchant_webhook`").
		Where(where).
		OrderBy("`app_id` ASC", "`id` DESC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build payin webhooks query failed: %v", err)
	}

	var rows []model.TPayinMerchantWebhook
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payin webhooks failed: %v", err)
	}

	items := make([]*pb.PayinMerchantWebhookInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toPayinMerchantWebhookInfo(&rows[i]))
	}
	return &pb.ListPayinMerchantWebhooksResp{Items: items}, nil
}
