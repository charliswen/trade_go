package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListReferrersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListReferrersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListReferrersLogic {
	return &ListReferrersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListReferrersLogic) ListReferrers(in *pb.ListReferrersReq) (*pb.ListReferrersResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ListReferrersResp{}, nil
}
