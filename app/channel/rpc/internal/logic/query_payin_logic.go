package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type QueryPayinLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewQueryPayinLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryPayinLogic {
	return &QueryPayinLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *QueryPayinLogic) QueryPayin(in *pb.QueryPayinReq) (*pb.QueryPayinResp, error) {
	// todo: add your logic here and delete this line

	return &pb.QueryPayinResp{}, nil
}
