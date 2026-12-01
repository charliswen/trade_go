package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/analytics/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/analytics/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListDailyProfitLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListDailyProfitLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListDailyProfitLogic {
	return &ListDailyProfitLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListDailyProfitLogic) ListDailyProfit(in *pb.ListDailyProfitReq) (*pb.ListDailyProfitResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ListDailyProfitResp{}, nil
}
