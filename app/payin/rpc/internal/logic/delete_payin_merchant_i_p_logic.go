package logic

import (
	"context"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payin/model"
	"github.com/charliswen/trade_go/app/payin/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payin/rpc/pb"
)

// DeletePayinMerchantIPLogic 负责删除指定的代收 API 调用 IP 白名单条目。
type DeletePayinMerchantIPLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeletePayinMerchantIPLogic 创建代收 API IP 白名单删除处理器。
func NewDeletePayinMerchantIPLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeletePayinMerchantIPLogic {
	return &DeletePayinMerchantIPLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeletePayinMerchantIP 按 id 删除代收 IP 白名单记录（go-zero Delete 自动同步清理行缓存）。
func (l *DeletePayinMerchantIPLogic) DeletePayinMerchantIP(in *pb.DeletePayinMerchantIPReq) (*pb.DeletePayinMerchantIPResp, error) {
	if in.Id == 0 {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}
	if _, err := l.svcCtx.MerchantIPModel.FindOne(l.ctx, int64(in.Id)); err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payin merchant ip not found")
		}
		return nil, status.Errorf(codes.Internal, "query payin merchant ip failed: %v", err)
	}
	if err := l.svcCtx.MerchantIPModel.Delete(l.ctx, int64(in.Id)); err != nil {
		return nil, status.Errorf(codes.Internal, "delete payin merchant ip failed: %v", err)
	}
	return &pb.DeletePayinMerchantIPResp{Deleted: true}, nil
}
