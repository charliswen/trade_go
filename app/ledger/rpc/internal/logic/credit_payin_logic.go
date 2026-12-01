package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreditPayinLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreditPayinLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreditPayinLogic {
	return &CreditPayinLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreditPayinLogic) CreditPayin(in *pb.CreditPayinReq) (*pb.CreditPayinResp, error) {
	// todo: add your logic here and delete this line

	return &pb.CreditPayinResp{}, nil
}
