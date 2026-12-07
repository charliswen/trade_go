package logic

import (
	"context"

	"trade_go/app/analytics/rpc/internal/svc"
	"trade_go/app/analytics/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateExportTaskLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateExportTaskLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateExportTaskLogic {
	return &CreateExportTaskLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateExportTaskLogic) CreateExportTask(in *pb.CreateExportTaskReq) (*pb.CreateExportTaskResp, error) {
	// todo: add your logic here and delete this line

	return &pb.CreateExportTaskResp{}, nil
}
