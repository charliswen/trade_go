package logic

import (
	"context"

	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreatePayinOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreatePayinOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePayinOrderLogic {
	return &CreatePayinOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreatePayinOrderLogic) CreatePayinOrder(in *pb.CreatePayinOrderReq) (*pb.CreatePayinOrderResp, error) {
	// todo: add your logic here and delete this line

	return &pb.CreatePayinOrderResp{}, nil
}
