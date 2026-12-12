package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/risk/rpc/internal/svc"
	"trade_go/app/risk/rpc/pb"
	"trade_go/pkg/mask"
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
	// PCI SSC [P0-4B]：风控入口强制截断卡 BIN 为最多前 6 位数字
	if in != nil && in.CardBin != "" {
		in.CardBin = mask.TruncateCardBIN(in.CardBin)
	}
	return &pb.EvaluateTransactionResp{}, nil
}
