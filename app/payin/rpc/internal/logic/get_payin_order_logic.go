package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/payin/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payin/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetPayinOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetPayinOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPayinOrderLogic {
	return &GetPayinOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetPayinOrderLogic) GetPayinOrder(in *pb.GetPayinOrderReq) (*pb.GetPayinOrderResp, error) {
	// todo: add your logic here and delete this line

	return &pb.GetPayinOrderResp{}, nil
}
