package logic

import (
	"context"

	"trade_go/app/im/rpc/internal/svc"
	"trade_go/app/im/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListGroupsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListGroupsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListGroupsLogic {
	return &ListGroupsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListGroupsLogic) ListGroups(in *pb.ListGroupsReq) (*pb.ListGroupsResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ListGroupsResp{}, nil
}
