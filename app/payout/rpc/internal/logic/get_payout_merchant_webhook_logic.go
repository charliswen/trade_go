package logic

import (
	"context"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// GetPayoutMerchantWebhookLogic 查询商户代付默认回调地址配置。
type GetPayoutMerchantWebhookLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetPayoutMerchantWebhookLogic 创建代付回调查询处理器。
func NewGetPayoutMerchantWebhookLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPayoutMerchantWebhookLogic {
	return &GetPayoutMerchantWebhookLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetPayoutMerchantWebhook 查询 t_payout_merchant_webhook。
func (l *GetPayoutMerchantWebhookLogic) GetPayoutMerchantWebhook(in *pb.GetPayoutMerchantWebhookReq) (*pb.GetPayoutMerchantWebhookResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	row, err := l.svcCtx.MerchantWebhookModel.FindOneByMerchantIdAppId(l.ctx, int64(in.MerchantId), int64(in.AppId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.GetPayoutMerchantWebhookResp{}, nil
		}
		return nil, status.Errorf(codes.Internal, "query payout merchant webhook: %v", err)
	}
	return &pb.GetPayoutMerchantWebhookResp{Item: webhookToPB(row)}, nil
}
