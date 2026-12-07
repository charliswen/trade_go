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

// UpsertPayoutMerchantWebhookLogic 配置商户代付默认异步回调 URL。
type UpsertPayoutMerchantWebhookLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayoutMerchantWebhookLogic 创建代付回调配置处理器。
func NewUpsertPayoutMerchantWebhookLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayoutMerchantWebhookLogic {
	return &UpsertPayoutMerchantWebhookLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayoutMerchantWebhook 按 (merchant_id, app_id) 写入或更新 t_payout_merchant_webhook。
func (l *UpsertPayoutMerchantWebhookLogic) UpsertPayoutMerchantWebhook(in *pb.UpsertPayoutMerchantWebhookReq) (*pb.UpsertPayoutMerchantWebhookResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	events := strings.TrimSpace(in.SubscribeEvents)
	if events == "" {
		events = "PAYOUT_SUCCESS,PAYOUT_PARTIAL,PAYOUT_FAIL"
	}
	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}
	existing, err := l.svcCtx.MerchantWebhookModel.FindOneByMerchantIdAppId(l.ctx, int64(in.MerchantId), int64(in.AppId))
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query payout merchant webhook: %v", err)
	}
	if existing != nil {
		existing.NotifyUrl = strings.TrimSpace(in.NotifyUrl)
		existing.SubscribeEvents = events
		existing.Status = st
		existing.UpdatedBy = int64(in.OperatorId)
		if err := l.svcCtx.MerchantWebhookModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update payout merchant webhook: %v", err)
		}
		return &pb.UpsertPayoutMerchantWebhookResp{Item: webhookToPB(existing)}, nil
	}
	row := &model.TPayoutMerchantWebhook{
		MerchantId:      int64(in.MerchantId),
		AppId:           int64(in.AppId),
		NotifyUrl:       strings.TrimSpace(in.NotifyUrl),
		SubscribeEvents: events,
		Status:          st,
		UpdatedBy:       int64(in.OperatorId),
	}
	res, err := l.svcCtx.MerchantWebhookModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert payout merchant webhook: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	return &pb.UpsertPayoutMerchantWebhookResp{Item: webhookToPB(row)}, nil
}

func webhookToPB(r *model.TPayoutMerchantWebhook) *pb.PayoutMerchantWebhookInfo {
	return &pb.PayoutMerchantWebhookInfo{
		Id:              uint64(r.Id),
		MerchantId:      uint64(r.MerchantId),
		AppId:           uint64(r.AppId),
		NotifyUrl:       r.NotifyUrl,
		SubscribeEvents: r.SubscribeEvents,
		Status:          int32(r.Status),
	}
}
