package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type VerifyMerchantAccessLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewVerifyMerchantAccessLogic(ctx context.Context, svcCtx *svc.ServiceContext) *VerifyMerchantAccessLogic {
	return &VerifyMerchantAccessLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *VerifyMerchantAccessLogic) VerifyMerchantAccess(in *pb.VerifyMerchantAccessReq) (*pb.VerifyMerchantAccessResp, error) {
	// todo: add your logic here and delete this line

	return &pb.VerifyMerchantAccessResp{}, nil
}
