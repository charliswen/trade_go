package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
)

// GetPayinOrderLogic 按平台订单号或 (merchant_id, merchant_order_no) 精确查询代收订单详情，支持商户归属防越权校验。
type GetPayinOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetPayinOrderLogic 创建代收单详情查询处理器。
func NewGetPayinOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPayinOrderLogic {
	return &GetPayinOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetPayinOrder 精确查询单笔代收订单；当传入 merchant_id > 0 时强制校验订单归属防止跨商户越权查询。
func (l *GetPayinOrderLogic) GetPayinOrder(in *pb.GetPayinOrderReq) (*pb.GetPayinOrderResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	merchantOrderNo := strings.TrimSpace(in.MerchantOrderNo)

	var (
		order *model.TPayinOrder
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
			return nil, status.Error(codes.NotFound, "payin order not found")
		}
		return nil, status.Errorf(codes.Internal, "query payin order: %v", err)
	}
	if in.MerchantId > 0 && uint64(order.MerchantId) != in.MerchantId {
		return nil, status.Error(codes.PermissionDenied, "payin order does not belong to merchant")
	}
	pbOrder := orderToPB(order)
	if pNo, pErr := l.svcCtx.OrderModel.FindPlatformUserNoByOrderNo(l.ctx, order.OrderNo); pErr == nil {
		pbOrder.PlatformUserNo = pNo
	}
	var pbCardExt *pb.PayinCardExtInfo
	if l.svcCtx.CardExtModel != nil {
		if ext, extErr := l.svcCtx.CardExtModel.FindOneByOrderNo(l.ctx, order.OrderNo); extErr == nil && ext != nil {
			pbCardExt = cardExtToPB(ext)
		}
	}
	return &pb.GetPayinOrderResp{Order: pbOrder, CardExt: pbCardExt}, nil
}
