package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/payout/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payout/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListPayoutOrdersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPayoutOrdersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutOrdersLogic {
	return &ListPayoutOrdersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListPayoutOrdersLogic) ListPayoutOrders(in *pb.ListPayoutOrdersReq) (*pb.ListPayoutOrdersResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ListPayoutOrdersResp{}, nil
}
