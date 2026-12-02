package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type DeductForDisputeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeductForDisputeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeductForDisputeLogic {
	return &DeductForDisputeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *DeductForDisputeLogic) DeductForDispute(in *pb.DeductForDisputeReq) (*pb.DeductForDisputeResp, error) {
	// todo: add your logic here and delete this line

	return &pb.DeductForDisputeResp{}, nil
}
