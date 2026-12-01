package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/payout/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payout/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreatePayoutOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreatePayoutOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePayoutOrderLogic {
	return &CreatePayoutOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreatePayoutOrderLogic) CreatePayoutOrder(in *pb.CreatePayoutOrderReq) (*pb.CreatePayoutOrderResp, error) {
	// todo: add your logic here and delete this line

	return &pb.CreatePayoutOrderResp{}, nil
}
