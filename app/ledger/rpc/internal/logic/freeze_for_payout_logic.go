package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type FreezeForPayoutLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewFreezeForPayoutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *FreezeForPayoutLogic {
	return &FreezeForPayoutLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *FreezeForPayoutLogic) FreezeForPayout(in *pb.FreezeForPayoutReq) (*pb.FreezeForPayoutResp, error) {
	// todo: add your logic here and delete this line

	return &pb.FreezeForPayoutResp{}, nil
}
