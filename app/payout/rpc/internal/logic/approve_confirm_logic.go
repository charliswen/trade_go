package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/payout/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payout/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ApproveConfirmLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewApproveConfirmLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ApproveConfirmLogic {
	return &ApproveConfirmLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ApproveConfirmLogic) ApproveConfirm(in *pb.ApproveConfirmReq) (*pb.ApproveConfirmResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ApproveConfirmResp{}, nil
}
