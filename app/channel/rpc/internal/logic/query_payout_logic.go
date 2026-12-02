package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type QueryPayoutLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewQueryPayoutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryPayoutLogic {
	return &QueryPayoutLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *QueryPayoutLogic) QueryPayout(in *pb.QueryPayoutReq) (*pb.QueryPayoutResp, error) {
	// todo: add your logic here and delete this line

	return &pb.QueryPayoutResp{}, nil
}
