package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/risk/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/risk/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type EvaluateTransactionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewEvaluateTransactionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *EvaluateTransactionLogic {
	return &EvaluateTransactionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *EvaluateTransactionLogic) EvaluateTransaction(in *pb.EvaluateTransactionReq) (*pb.EvaluateTransactionResp, error) {
	// todo: add your logic here and delete this line

	return &pb.EvaluateTransactionResp{}, nil
}
