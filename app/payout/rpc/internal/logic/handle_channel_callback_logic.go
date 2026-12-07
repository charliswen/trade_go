package logic

import (
	"context"

	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type HandleChannelCallbackLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewHandleChannelCallbackLogic(ctx context.Context, svcCtx *svc.ServiceContext) *HandleChannelCallbackLogic {
	return &HandleChannelCallbackLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *HandleChannelCallbackLogic) HandleChannelCallback(in *pb.HandleChannelCallbackReq) (*pb.HandleChannelCallbackResp, error) {
	// todo: add your logic here and delete this line

	return &pb.HandleChannelCallbackResp{}, nil
}
