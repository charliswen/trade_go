package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/risk/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/risk/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListNameListLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListNameListLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListNameListLogic {
	return &ListNameListLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListNameListLogic) ListNameList(in *pb.ListNameListReq) (*pb.ListNameListResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ListNameListResp{}, nil
}
