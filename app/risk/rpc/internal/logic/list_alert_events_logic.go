package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/risk/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/risk/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListAlertEventsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListAlertEventsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListAlertEventsLogic {
	return &ListAlertEventsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListAlertEventsLogic) ListAlertEvents(in *pb.ListAlertEventsReq) (*pb.ListAlertEventsResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ListAlertEventsResp{}, nil
}
