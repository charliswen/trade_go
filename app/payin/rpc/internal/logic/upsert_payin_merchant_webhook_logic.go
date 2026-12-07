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

// UpsertPayinMerchantWebhookLogic 配置商户代收默认异步回调 URL 与同步跳转 URL。
type UpsertPayinMerchantWebhookLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayinMerchantWebhookLogic 创建代收回调地址维护处理器。
func NewUpsertPayinMerchantWebhookLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayinMerchantWebhookLogic {
	return &UpsertPayinMerchantWebhookLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayinMerchantWebhook 按 (merchant_id, app_id) 写入或更新 t_payin_merchant_webhook。
func (l *UpsertPayinMerchantWebhookLogic) UpsertPayinMerchantWebhook(in *pb.UpsertPayinMerchantWebhookReq) (*pb.UpsertPayinMerchantWebhookResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	notifyURL := strings.TrimSpace(in.NotifyUrl)
	returnURL := strings.TrimSpace(in.ReturnUrl)
	events := strings.TrimSpace(in.SubscribeEvents)
	if events == "" {
		events = "PAYIN_SUCCESS,PAYIN_FAIL,REFUND,DISPUTE"
	}
	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}

	existing, err := l.svcCtx.MerchantWebhookModel.FindOneByMerchantIdAppId(l.ctx, int64(in.MerchantId), int64(in.AppId))
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query payin merchant webhook: %v", err)
	}
	if existing != nil {
		existing.NotifyUrl = notifyURL
		existing.ReturnUrl = returnURL
		existing.SubscribeEvents = events
		existing.Status = st
		existing.UpdatedBy = int64(in.OperatorId)
		if err := l.svcCtx.MerchantWebhookModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update payin merchant webhook: %v", err)
		}
		return &pb.UpsertPayinMerchantWebhookResp{Item: webhookToPB(existing)}, nil
	}

	row := &model.TPayinMerchantWebhook{
		MerchantId:      int64(in.MerchantId),
		AppId:           int64(in.AppId),
		NotifyUrl:       notifyURL,
		ReturnUrl:       returnURL,
		SubscribeEvents: events,
		Status:          st,
		UpdatedBy:       int64(in.OperatorId),
	}
	res, err := l.svcCtx.MerchantWebhookModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert payin merchant webhook: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	return &pb.UpsertPayinMerchantWebhookResp{Item: webhookToPB(row)}, nil
}

func webhookToPB(r *model.TPayinMerchantWebhook) *pb.PayinMerchantWebhookInfo {
	return &pb.PayinMerchantWebhookInfo{
		Id:              uint64(r.Id),
		MerchantId:      uint64(r.MerchantId),
		AppId:           uint64(r.AppId),
		NotifyUrl:       r.NotifyUrl,
		ReturnUrl:       r.ReturnUrl,
		SubscribeEvents: r.SubscribeEvents,
		Status:          int32(r.Status),
	}
}
