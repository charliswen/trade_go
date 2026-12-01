package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type SettlePayoutLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSettlePayoutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SettlePayoutLogic {
	return &SettlePayoutLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *SettlePayoutLogic) SettlePayout(in *pb.SettlePayoutReq) (*pb.SettlePayoutResp, error) {
	// todo: add your logic here and delete this line

	return &pb.SettlePayoutResp{}, nil
}
