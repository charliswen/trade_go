package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/notify/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/notify/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type EnqueueWebhookLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewEnqueueWebhookLogic(ctx context.Context, svcCtx *svc.ServiceContext) *EnqueueWebhookLogic {
	return &EnqueueWebhookLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *EnqueueWebhookLogic) EnqueueWebhook(in *pb.EnqueueWebhookReq) (*pb.EnqueueWebhookResp, error) {
	// todo: add your logic here and delete this line

	return &pb.EnqueueWebhookResp{}, nil
}
