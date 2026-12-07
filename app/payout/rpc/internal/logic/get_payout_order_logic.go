package logic

import (
	"context"

	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetPayoutOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetPayoutOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPayoutOrderLogic {
	return &GetPayoutOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetPayoutOrderLogic) GetPayoutOrder(in *pb.GetPayoutOrderReq) (*pb.GetPayoutOrderResp, error) {
	// todo: add your logic here and delete this line

	return &pb.GetPayoutOrderResp{}, nil
}
