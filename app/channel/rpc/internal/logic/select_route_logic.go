package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type SelectRouteLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSelectRouteLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SelectRouteLogic {
	return &SelectRouteLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *SelectRouteLogic) SelectRoute(in *pb.SelectRouteReq) (*pb.SelectRouteResp, error) {
	// todo: add your logic here and delete this line

	return &pb.SelectRouteResp{}, nil
}
