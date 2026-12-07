package logic

import (
	"context"
	"database/sql"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/domain"
	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/pkg/httpx"
)

// UpsertPayoutMerchantWebhookLogic 负责按 (merchant_id, app_id) 创建或更新代付异步回调配置。
type UpsertPayoutMerchantWebhookLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayoutMerchantWebhookLogic 创建代付 Webhook 保存处理器。
func NewUpsertPayoutMerchantWebhookLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayoutMerchantWebhookLogic {
	return &UpsertPayoutMerchantWebhookLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayoutMerchantWebhook 校验代付回调 URL 与订阅事件后按 (merchant_id, app_id) 幂等保存；
// 若 notify_url 发生变化，重置连通性测试状态等待重新验通。
func (l *UpsertPayoutMerchantWebhookLogic) UpsertPayoutMerchantWebhook(in *pb.UpsertPayoutMerchantWebhookReq) (*pb.UpsertPayoutMerchantWebhookResp, error) {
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
	events, err := domain.NormalizeWebhookEvents(in.SubscribeEvents)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	current, err := l.svcCtx.MerchantWebhookModel.FindOneByMerchantIdAppId(l.ctx, int64(in.MerchantId), int64(in.AppId))
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query payout webhook failed: %v", err)
	}

	if errors.Is(err, model.ErrNotFound) {
		res, err := l.svcCtx.MerchantWebhookModel.Insert(l.ctx, &model.TPayoutMerchantWebhook{
			MerchantId:      int64(in.MerchantId),
			AppId:           int64(in.AppId),
			NotifyUrl:       notifyURL,
			SubscribeEvents: events,
			Status:          int64(st),
			VerifyStatus:    0,
			UpdatedBy:       int64(in.OperatorId),
		})
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert payout webhook failed: %v", err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, status.Errorf(codes.Internal, "read inserted payout webhook id failed: %v", err)
		}
		created, err := l.svcCtx.MerchantWebhookModel.FindOne(l.ctx, id)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "load created payout webhook failed: %v", err)
		}
		return &pb.UpsertPayoutMerchantWebhookResp{Item: toPayoutMerchantWebhookInfo(created)}, nil
	}

	if current.NotifyUrl != notifyURL {
		current.VerifyStatus = 0
		current.LastVerifiedAt = sql.NullTime{}
	}
	current.NotifyUrl = notifyURL
	current.SubscribeEvents = events
	current.Status = int64(st)
	current.UpdatedBy = int64(in.OperatorId)
	if err := l.svcCtx.MerchantWebhookModel.Update(l.ctx, current); err != nil {
		return nil, status.Errorf(codes.Internal, "update payout webhook failed: %v", err)
	}
	_ = l.svcCtx.MerchantWebhookModel.EvictCache(l.ctx, current.Id, current.MerchantId, current.AppId)

	updated, err := l.svcCtx.MerchantWebhookModel.FindOne(l.ctx, current.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload payout webhook failed: %v", err)
	}
	return &pb.UpsertPayoutMerchantWebhookResp{Item: toPayoutMerchantWebhookInfo(updated)}, nil
}
