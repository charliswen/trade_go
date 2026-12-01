package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/analytics/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/analytics/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetTrendDashboardLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetTrendDashboardLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetTrendDashboardLogic {
	return &GetTrendDashboardLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetTrendDashboardLogic) GetTrendDashboard(in *pb.GetTrendDashboardReq) (*pb.GetTrendDashboardResp, error) {
	// todo: add your logic here and delete this line

	return &pb.GetTrendDashboardResp{}, nil
}
