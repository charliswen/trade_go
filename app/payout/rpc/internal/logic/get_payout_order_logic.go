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

// GetPayoutOrderLogic 按平台单号或 (merchant_id, merchant_order_no) 精确查询代付订单，支持商户防越权校验。
type GetPayoutOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetPayoutOrderLogic 创建代付单详情查询处理器。
func NewGetPayoutOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPayoutOrderLogic {
	return &GetPayoutOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetPayoutOrder 精确查询单笔代付订单；传入 merchant_id > 0 时强校验归属。
func (l *GetPayoutOrderLogic) GetPayoutOrder(in *pb.GetPayoutOrderReq) (*pb.GetPayoutOrderResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	merchantOrderNo := strings.TrimSpace(in.MerchantOrderNo)
	var (
		order *model.TPayoutOrder
		err   error
	)
	switch {
	case orderNo != "":
		order, err = l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, orderNo)
	case in.MerchantId > 0 && merchantOrderNo != "":
		order, err = l.svcCtx.OrderModel.FindOneByMerchantIdMerchantOrderNo(l.ctx, int64(in.MerchantId), merchantOrderNo)
	default:
		return nil, status.Error(codes.InvalidArgument, "order_no or (merchant_id + merchant_order_no) is required")
	}
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout order not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout order: %v", err)
	}
	if in.MerchantId > 0 && uint64(order.MerchantId) != in.MerchantId {
		return nil, status.Error(codes.PermissionDenied, "payout order does not belong to merchant")
	}
	pbOrder := orderToPB(order)
	if mID, pNo, idErr := l.svcCtx.OrderModel.FindUserIdentityByOrderNo(l.ctx, order.OrderNo); idErr == nil {
		pbOrder.MemberId = mID
		pbOrder.PlatformUserNo = pNo
	}
	return &pb.GetPayoutOrderResp{Order: pbOrder}, nil
}
