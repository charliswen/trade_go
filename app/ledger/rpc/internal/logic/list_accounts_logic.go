package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListAccountsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListAccountsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListAccountsLogic {
	return &ListAccountsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListAccountsLogic) ListAccounts(in *pb.ListAccountsReq) (*pb.ListAccountsResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ListAccountsResp{}, nil
}
