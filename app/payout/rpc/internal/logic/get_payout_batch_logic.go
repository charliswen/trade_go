package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// GetPayoutBatchLogic 查询单个批量代付批次详情及其关联的子订单分页列表。
type GetPayoutBatchLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetPayoutBatchLogic 创建批量代付批次详情处理器。
func NewGetPayoutBatchLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPayoutBatchLogic {
	return &GetPayoutBatchLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetPayoutBatch 返回批次主单及关联的 t_payout_order 子单列表。
func (l *GetPayoutBatchLogic) GetPayoutBatch(in *pb.GetPayoutBatchReq) (*pb.GetPayoutBatchResp, error) {
	batchNo := strings.TrimSpace(in.BatchNo)
	if batchNo == "" {
		return nil, status.Error(codes.InvalidArgument, "batch_no is required")
	}
	batch, err := l.svcCtx.BatchModel.FindOneByBatchNo(l.ctx, batchNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout batch not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout batch: %v", err)
	}

	page, pageSize := normalizePage(in.Page, in.PageSize)
	ordersResp, err := NewListPayoutOrdersLogic(l.ctx, l.svcCtx).ListPayoutOrders(&pb.ListPayoutOrdersReq{
		Page:     page,
		PageSize: pageSize,
		BatchNo:  batchNo,
	})
	if err != nil {
		return nil, err
	}
	return &pb.GetPayoutBatchResp{
		Batch:       batchToPB(batch),
		OrdersTotal: ordersResp.Total,
		Orders:      ordersResp.Items,
	}, nil
}
