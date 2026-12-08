package logic

import (
	"context"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
)

// GetMerchantKYBLogic 查询单商户 KYB 合规资质详情。
type GetMerchantKYBLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetMerchantKYBLogic 创建商户 KYB 详情查询处理器。
func NewGetMerchantKYBLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetMerchantKYBLogic {
	return &GetMerchantKYBLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetMerchantKYB 返回商户的 1:1 KYB 合规资质信息，未提交过则返回 exists=false。
func (l *GetMerchantKYBLogic) GetMerchantKYB(in *pb.GetMerchantKYBReq) (*pb.GetMerchantKYBResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	merchant, err := l.svcCtx.MerchantModel.FindOne(l.ctx, int64(in.MerchantId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant: %v", err)
	}
	kyb, err := l.svcCtx.KybModel.FindOneByMerchantId(l.ctx, int64(in.MerchantId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.GetMerchantKYBResp{Exists: false}, nil
		}
		return nil, status.Errorf(codes.Internal, "query merchant kyb: %v", err)
	}
	return &pb.GetMerchantKYBResp{
		Exists: true,
		Kyb:    kybModelToPB(kyb, merchant.MerchantNo, merchant.MerchantName),
	}, nil
}
