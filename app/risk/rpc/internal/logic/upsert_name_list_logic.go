package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/risk/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/risk/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpsertNameListLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpsertNameListLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertNameListLogic {
	return &UpsertNameListLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpsertNameListLogic) UpsertNameList(in *pb.UpsertNameListReq) (*pb.UpsertNameListResp, error) {
	// todo: add your logic here and delete this line

	return &pb.UpsertNameListResp{}, nil
}
