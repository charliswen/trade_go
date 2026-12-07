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

// ListPayinMerchantKeysLogic 查询商户代收密钥列表（仅返回脱敏元信息，严禁返回明文对称密钥）。
type ListPayinMerchantKeysLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayinMerchantKeysLogic 创建代收密钥列表查询处理器。
func NewListPayinMerchantKeysLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinMerchantKeysLogic {
	return &ListPayinMerchantKeysLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayinMerchantKeys 按商户/应用/状态查询 t_payin_merchant_key。
func (l *ListPayinMerchantKeysLogic) ListPayinMerchantKeys(in *pb.ListPayinMerchantKeysReq) (*pb.ListPayinMerchantKeysResp, error) {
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
	var rows []model.TPayinMerchantKey
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`key_no`,`merchant_id`,`app_id`,`env`,`key_name`,`sign_alg`,`key_bits`,`public_key`,`secret_ciphertext`,`platform_key_ver`,`status`,`expired_at`,`created_by`,`updated_by`,`created_at`,`updated_at` FROM `t_payin_merchant_key` "+where+" ORDER BY `id` DESC LIMIT 200",
		args...,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "list payin merchant keys: %v", err)
	}
	items := make([]*pb.PayinMerchantKeyInfo, 0, len(rows))
	for i := range rows {
		items = append(items, keyToPB(&rows[i]))
	}
	return &pb.ListPayinMerchantKeysResp{Items: items}, nil
}
