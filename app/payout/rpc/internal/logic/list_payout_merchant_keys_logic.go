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

// ListPayoutMerchantKeysLogic 负责查询代付商户 API 密钥列表（按状态与创建时间排序，绝不拉取对称密钥密文）。
type ListPayoutMerchantKeysLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutMerchantKeysLogic 创建代付商户密钥列表查询处理器。
func NewListPayoutMerchantKeysLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutMerchantKeysLogic {
	return &ListPayoutMerchantKeysLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutMerchantKeys 按商户、应用、环境与状态筛选代付密钥列表，SQL 层仅投影密文存在布尔标志。
func (l *ListPayoutMerchantKeysLogic) ListPayoutMerchantKeys(in *pb.ListPayoutMerchantKeysReq) (*pb.ListPayoutMerchantKeysResp, error) {
	where := sq.And{}
	if in.MerchantId > 0 {
		where = append(where, sq.Eq{"`merchant_id`": in.MerchantId})
	}
	if in.AppId > 0 {
		where = append(where, sq.Eq{"`app_id`": in.AppId})
	}
	if in.Env > 0 {
		where = append(where, sq.Eq{"`env`": in.Env})
	}
	if in.Status > 0 {
		where = append(where, sq.Eq{"`status`": in.Status})
	}

	sqlStr, args, err := dbx.Builder().
		Select(
			"`id`", "`key_no`", "`merchant_id`", "`app_id`", "`env`", "`key_name`",
			"`sign_alg`", "`key_bits`", "`public_key`",
			// 列表查询禁止读取真实密文，仅返回是否已托管非空标志供 toPayoutMerchantKeyInfo 映射 has_secret。
			"CASE WHEN `secret_ciphertext` IS NOT NULL AND `secret_ciphertext` <> '' THEN '1' ELSE '' END AS `secret_ciphertext`",
			"`platform_key_ver`", "`status`", "`expired_at`", "`created_by`", "`updated_by`",
			"`created_at`", "`updated_at`",
		).
		From("`t_payout_merchant_key`").
		Where(where).
		OrderBy("`status` ASC", "`id` DESC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build payout merchant keys query failed: %v", err)
	}

	var rows []model.TPayoutMerchantKey
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payout merchant keys failed: %v", err)
	}

	items := make([]*pb.PayoutMerchantKeyInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toPayoutMerchantKeyInfo(&rows[i]))
	}
	return &pb.ListPayoutMerchantKeysResp{Items: items}, nil
}
