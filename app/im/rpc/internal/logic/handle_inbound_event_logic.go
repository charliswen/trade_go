package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/im/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/im/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type HandleInboundEventLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewHandleInboundEventLogic(ctx context.Context, svcCtx *svc.ServiceContext) *HandleInboundEventLogic {
	return &HandleInboundEventLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *HandleInboundEventLogic) HandleInboundEvent(in *pb.HandleInboundEventReq) (*pb.HandleInboundEventResp, error) {
	// todo: add your logic here and delete this line

	return &pb.HandleInboundEventResp{}, nil
}
