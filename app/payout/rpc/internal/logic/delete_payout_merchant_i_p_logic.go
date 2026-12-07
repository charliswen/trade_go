package logic

import (
	"context"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payout/model"
	"github.com/charliswen/trade_go/app/payout/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payout/rpc/pb"
)

// DeletePayoutMerchantIPLogic 负责删除指定的代付 API 调用 IP 白名单条目。
type DeletePayoutMerchantIPLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeletePayoutMerchantIPLogic 创建代付 API IP 白名单删除处理器。
func NewDeletePayoutMerchantIPLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeletePayoutMerchantIPLogic {
	return &DeletePayoutMerchantIPLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeletePayoutMerchantIP 按 id 删除代付 IP 白名单记录（go-zero Delete 自动同步清理行缓存）。
func (l *DeletePayoutMerchantIPLogic) DeletePayoutMerchantIP(in *pb.DeletePayoutMerchantIPReq) (*pb.DeletePayoutMerchantIPResp, error) {
	if in.Id == 0 {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}
	if _, err := l.svcCtx.MerchantIPModel.FindOne(l.ctx, int64(in.Id)); err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout merchant ip not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout merchant ip failed: %v", err)
	}
	if err := l.svcCtx.MerchantIPModel.Delete(l.ctx, int64(in.Id)); err != nil {
		return nil, status.Errorf(codes.Internal, "delete payout merchant ip failed: %v", err)
	}
	return &pb.DeletePayoutMerchantIPResp{Deleted: true}, nil
}
