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

// ListPayinMerchantKeysLogic 负责查询代收商户 API 密钥列表（按状态与创建时间排序，绝不拉取对称密钥密文）。
type ListPayinMerchantKeysLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayinMerchantKeysLogic 创建代收商户密钥列表查询处理器。
func NewListPayinMerchantKeysLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinMerchantKeysLogic {
	return &ListPayinMerchantKeysLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayinMerchantKeys 按商户、应用、环境与状态筛选代收密钥列表，SQL 层仅投影密文存在布尔标志。
func (l *ListPayinMerchantKeysLogic) ListPayinMerchantKeys(in *pb.ListPayinMerchantKeysReq) (*pb.ListPayinMerchantKeysResp, error) {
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
			// 列表查询禁止读取真实密文，仅返回是否已托管非空标志供 toPayinMerchantKeyInfo 映射 has_secret。
			"CASE WHEN `secret_ciphertext` IS NOT NULL AND `secret_ciphertext` <> '' THEN '1' ELSE '' END AS `secret_ciphertext`",
			"`platform_key_ver`", "`status`", "`expired_at`", "`created_by`", "`updated_by`",
			"`created_at`", "`updated_at`",
		).
		From("`t_payin_merchant_key`").
		Where(where).
		OrderBy("`status` ASC", "`id` DESC").
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build payin merchant keys query failed: %v", err)
	}

	var rows []model.TPayinMerchantKey
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, sqlStr, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query payin merchant keys failed: %v", err)
	}

	items := make([]*pb.PayinMerchantKeyInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toPayinMerchantKeyInfo(&rows[i]))
	}
	return &pb.ListPayinMerchantKeysResp{Items: items}, nil
}
