package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetFxRateLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetFxRateLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetFxRateLogic {
	return &GetFxRateLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetFxRateLogic) GetFxRate(in *pb.GetFxRateReq) (*pb.GetFxRateResp, error) {
	// todo: add your logic here and delete this line

	return &pb.GetFxRateResp{}, nil
}
