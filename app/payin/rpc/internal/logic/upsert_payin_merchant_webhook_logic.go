package logic

import (
	"context"
	"database/sql"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/domain"
	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/pkg/httpx"
)

// UpsertPayinMerchantWebhookLogic 负责按 (merchant_id, app_id) 创建或更新代收异步回调配置。
type UpsertPayinMerchantWebhookLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayinMerchantWebhookLogic 创建代收 Webhook 保存处理器。
func NewUpsertPayinMerchantWebhookLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayinMerchantWebhookLogic {
	return &UpsertPayinMerchantWebhookLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayinMerchantWebhook 校验回调 URL 与订阅事件后按 (merchant_id, app_id) 幂等保存；
// 若 notify_url 发生变化，重置连通性测试状态等待重新验通。
func (l *UpsertPayinMerchantWebhookLogic) UpsertPayinMerchantWebhook(in *pb.UpsertPayinMerchantWebhookReq) (*pb.UpsertPayinMerchantWebhookResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	st := in.Status
	if st == 0 {
		st = 1
	}
	if st != 1 && st != 2 {
		return nil, status.Error(codes.InvalidArgument, "status must be 1 (enabled) or 2 (disabled)")
	}
	notifyURL, err := domain.ValidateWebhookURL(in.NotifyUrl, st == 1)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if notifyURL != "" {
		if urlErr := httpx.ValidateOutboundURL(notifyURL, httpx.OutboundURLOptionsForMode(l.svcCtx.Config.Mode, true)); urlErr != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid notify_url: %v", urlErr)
		}
	}
	returnURL, err := domain.ValidateWebhookURL(in.ReturnUrl, false)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	events, err := domain.NormalizeWebhookEvents(in.SubscribeEvents)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	current, err := l.svcCtx.MerchantWebhookModel.FindOneByMerchantIdAppId(l.ctx, int64(in.MerchantId), int64(in.AppId))
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query payin webhook failed: %v", err)
	}

	if errors.Is(err, model.ErrNotFound) {
		res, err := l.svcCtx.MerchantWebhookModel.Insert(l.ctx, &model.TPayinMerchantWebhook{
			MerchantId:      int64(in.MerchantId),
			AppId:           int64(in.AppId),
			NotifyUrl:       notifyURL,
			ReturnUrl:       returnURL,
			SubscribeEvents: events,
			Status:          int64(st),
			VerifyStatus:    0,
			UpdatedBy:       int64(in.OperatorId),
		})
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert payin webhook failed: %v", err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, status.Errorf(codes.Internal, "read inserted payin webhook id failed: %v", err)
		}
		created, err := l.svcCtx.MerchantWebhookModel.FindOne(l.ctx, id)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "load created payin webhook failed: %v", err)
		}
		return &pb.UpsertPayinMerchantWebhookResp{Item: toPayinMerchantWebhookInfo(created)}, nil
	}

	if current.NotifyUrl != notifyURL {
		current.VerifyStatus = 0
		current.LastVerifiedAt = sql.NullTime{}
	}
	current.NotifyUrl = notifyURL
	current.ReturnUrl = returnURL
	current.SubscribeEvents = events
	current.Status = int64(st)
	current.UpdatedBy = int64(in.OperatorId)
	if err := l.svcCtx.MerchantWebhookModel.Update(l.ctx, current); err != nil {
		return nil, status.Errorf(codes.Internal, "update payin webhook failed: %v", err)
	}
	_ = l.svcCtx.MerchantWebhookModel.EvictCache(l.ctx, current.Id, current.MerchantId, current.AppId)

	updated, err := l.svcCtx.MerchantWebhookModel.FindOne(l.ctx, current.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload payin webhook failed: %v", err)
	}
	return &pb.UpsertPayinMerchantWebhookResp{Item: toPayinMerchantWebhookInfo(updated)}, nil
}
