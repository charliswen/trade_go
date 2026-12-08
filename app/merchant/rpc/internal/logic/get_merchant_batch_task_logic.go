package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
)

// GetMerchantBatchTaskLogic 查询单个批量修改任务主信息及其全部单户执行明细。
type GetMerchantBatchTaskLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetMerchantBatchTaskLogic 创建批量修改任务详情查询处理器。
func NewGetMerchantBatchTaskLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetMerchantBatchTaskLogic {
	return &GetMerchantBatchTaskLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetMerchantBatchTask 根据 batch_no 返回任务主信息及单户明细列表。
func (l *GetMerchantBatchTaskLogic) GetMerchantBatchTask(in *pb.GetMerchantBatchTaskReq) (*pb.GetMerchantBatchTaskResp, error) {
	batchNo := strings.TrimSpace(in.BatchNo)
	if batchNo == "" {
		return nil, status.Error(codes.InvalidArgument, "batch_no is required")
	}
	taskRow, err := l.svcCtx.BatchTaskModel.FindOneByBatchNo(l.ctx, batchNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant batch task not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant batch task: %v", err)
	}
	items, err := listBatchTaskItems(l.ctx, l.svcCtx, taskRow.BatchNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "query merchant batch task items: %v", err)
	}
	return &pb.GetMerchantBatchTaskResp{
		Task:  batchTaskModelToPB(taskRow),
		Items: items,
	}, nil
}
