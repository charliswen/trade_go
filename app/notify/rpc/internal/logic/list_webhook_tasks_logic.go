package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/notify/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/notify/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListWebhookTasksLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListWebhookTasksLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListWebhookTasksLogic {
	return &ListWebhookTasksLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListWebhookTasksLogic) ListWebhookTasks(in *pb.ListWebhookTasksReq) (*pb.ListWebhookTasksResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ListWebhookTasksResp{}, nil
}
