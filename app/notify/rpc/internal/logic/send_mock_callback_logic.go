package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/notify/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/notify/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type SendMockCallbackLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSendMockCallbackLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SendMockCallbackLogic {
	return &SendMockCallbackLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *SendMockCallbackLogic) SendMockCallback(in *pb.SendMockCallbackReq) (*pb.SendMockCallbackResp, error) {
	// todo: add your logic here and delete this line

	return &pb.SendMockCallbackResp{}, nil
}
