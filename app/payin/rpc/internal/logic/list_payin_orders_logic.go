package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/payin/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payin/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListPayinOrdersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPayinOrdersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinOrdersLogic {
	return &ListPayinOrdersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListPayinOrdersLogic) ListPayinOrders(in *pb.ListPayinOrdersReq) (*pb.ListPayinOrdersResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ListPayinOrdersResp{}, nil
}
