package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListCommissionStatementsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListCommissionStatementsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCommissionStatementsLogic {
	return &ListCommissionStatementsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListCommissionStatementsLogic) ListCommissionStatements(in *pb.ListCommissionStatementsReq) (*pb.ListCommissionStatementsResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ListCommissionStatementsResp{}, nil
}
