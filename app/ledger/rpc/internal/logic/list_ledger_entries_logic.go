package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListLedgerEntriesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListLedgerEntriesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListLedgerEntriesLogic {
	return &ListLedgerEntriesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListLedgerEntriesLogic) ListLedgerEntries(in *pb.ListLedgerEntriesReq) (*pb.ListLedgerEntriesResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ListLedgerEntriesResp{}, nil
}
