package logic

import (
	"context"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
)

// GetPayinMerchantWebhookLogic 查询指定商户/应用的代收默认回调地址配置。
type GetPayinMerchantWebhookLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetPayinMerchantWebhookLogic 创建代收回调地址查询处理器。
func NewGetPayinMerchantWebhookLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPayinMerchantWebhookLogic {
	return &GetPayinMerchantWebhookLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetPayinMerchantWebhook 查询 t_payin_merchant_webhook。
func (l *GetPayinMerchantWebhookLogic) GetPayinMerchantWebhook(in *pb.GetPayinMerchantWebhookReq) (*pb.GetPayinMerchantWebhookResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	row, err := l.svcCtx.MerchantWebhookModel.FindOneByMerchantIdAppId(l.ctx, int64(in.MerchantId), int64(in.AppId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.GetPayinMerchantWebhookResp{}, nil
		}
		return nil, status.Errorf(codes.Internal, "query payin merchant webhook: %v", err)
	}
	return &pb.GetPayinMerchantWebhookResp{Item: webhookToPB(row)}, nil
}
