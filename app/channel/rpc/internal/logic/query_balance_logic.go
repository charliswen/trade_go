package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type QueryBalanceLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewQueryBalanceLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryBalanceLogic {
	return &QueryBalanceLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *QueryBalanceLogic) QueryBalance(in *pb.QueryBalanceReq) (*pb.QueryBalanceResp, error) {
	// todo: add your logic here and delete this line

	return &pb.QueryBalanceResp{}, nil
}
