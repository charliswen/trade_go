package logic

import (
	"context"

	"github.com/charliswen/trade_go/app/risk/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/risk/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ReportAlertSignalLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewReportAlertSignalLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReportAlertSignalLogic {
	return &ReportAlertSignalLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ReportAlertSignalLogic) ReportAlertSignal(in *pb.ReportAlertSignalReq) (*pb.ReportAlertSignalResp, error) {
	// todo: add your logic here and delete this line

	return &pb.ReportAlertSignalResp{}, nil
}
