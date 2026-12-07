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

// ListPayoutMerchantKeysLogic 查询商户代付密钥列表（脱敏返回，严禁返回明文对称密钥）。
type ListPayoutMerchantKeysLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutMerchantKeysLogic 创建代付密钥查询处理器。
func NewListPayoutMerchantKeysLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutMerchantKeysLogic {
	return &ListPayoutMerchantKeysLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutMerchantKeys 查询 t_payout_merchant_key。
func (l *ListPayoutMerchantKeysLogic) ListPayoutMerchantKeys(in *pb.ListPayoutMerchantKeysReq) (*pb.ListPayoutMerchantKeysResp, error) {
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
	var rows []model.TPayoutMerchantKey
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`key_no`,`merchant_id`,`app_id`,`env`,`key_name`,`sign_alg`,`key_bits`,`public_key`,`secret_ciphertext`,`platform_key_ver`,`status`,`expired_at`,`created_by`,`updated_by`,`created_at`,`updated_at` FROM `t_payout_merchant_key` "+where+" ORDER BY `id` DESC LIMIT 200",
		args...,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "list payout merchant keys: %v", err)
	}
	items := make([]*pb.PayoutMerchantKeyInfo, 0, len(rows))
	for i := range rows {
		items = append(items, keyToPB(&rows[i]))
	}
	return &pb.ListPayoutMerchantKeysResp{Items: items}, nil
}
