package logic

import (
	"context"

	"trade_go/app/notify/rpc/internal/svc"
	"trade_go/app/notify/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ResendWebhookLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewResendWebhookLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ResendWebhookLogic {
	return &ResendWebhookLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ResendWebhookLogic) ResendWebhook(in *pb.ResendWebhookReq) (*pb.ResendWebhookResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ResendWebhookResp{}, nil
}
