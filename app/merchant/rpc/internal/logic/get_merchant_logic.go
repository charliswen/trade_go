package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
)

// GetMerchantLogic 负责按主键 ID 或商户号查询商户基础档案、已开通币种及生效介绍人列表。
type GetMerchantLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetMerchantLogic 创建商户详情查询逻辑处理器。
func NewGetMerchantLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetMerchantLogic {
	return &GetMerchantLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetMerchant 查询商户主档并聚合已启用币种和未软删的介绍人 ID 列表。
func (l *GetMerchantLogic) GetMerchant(in *pb.GetMerchantReq) (*pb.GetMerchantResp, error) {
	var (
		m   *model.TMerchant
		err error
	)
	switch {
	case in.Id > 0:
		m, err = l.svcCtx.MerchantModel.FindOne(l.ctx, int64(in.Id))
	case strings.TrimSpace(in.MerchantNo) != "":
		m, err = l.svcCtx.MerchantModel.FindOneByMerchantNo(l.ctx, strings.TrimSpace(in.MerchantNo))
	default:
		return nil, status.Error(codes.InvalidArgument, "id or merchant_no is required")
	}
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant failed: %v", err)
	}

	// 聚合商户当前已启用的业务币种
	var currencies []string
	_ = l.svcCtx.DB.QueryRowsCtx(l.ctx, &currencies,
		"SELECT currency FROM t_merchant_currency WHERE merchant_id = ? AND status = 1 ORDER BY id ASC", m.Id)

	// 聚合有效且未软删的介绍人绑定关系
	var referrerIDs []uint64
	_ = l.svcCtx.DB.QueryRowsCtx(l.ctx, &referrerIDs,
		"SELECT referrer_id FROM t_merchant_referrer WHERE merchant_id = ? AND status = 1 AND deleted_ts = 0 ORDER BY id ASC", m.Id)

	// 聚合商户所属启用中的商户分组 ID 列表
	groupIDs := loadActiveGroupIDs(l.ctx, l.svcCtx.DB, m.Id)

	return &pb.GetMerchantResp{
		Merchant:    toMerchantInfo(m),
		Currencies:  currencies,
		ReferrerIds: referrerIDs,
		GroupIds:    groupIDs,
	}, nil
}
