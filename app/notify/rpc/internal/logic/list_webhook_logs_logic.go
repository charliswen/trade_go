package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/notify/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/notify/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListWebhookLogsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListWebhookLogsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListWebhookLogsLogic {
	return &ListWebhookLogsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListWebhookLogsLogic) ListWebhookLogs(in *pb.ListWebhookLogsReq) (*pb.ListWebhookLogsResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ListWebhookLogsResp{}, nil
}
