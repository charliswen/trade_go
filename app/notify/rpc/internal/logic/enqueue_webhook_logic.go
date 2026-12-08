package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/notify/dispatcher"
	"trade_go/app/notify/model"
	"trade_go/app/notify/rpc/internal/svc"
	"trade_go/app/notify/rpc/pb"
	"trade_go/pkg/httpx"
	"trade_go/pkg/idgen"
)

// EnqueueWebhookLogic 负责幂等创建商户异步 Webhook 通知任务并立即触发首次投递。
type EnqueueWebhookLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewEnqueueWebhookLogic 创建商户回调入队处理器。
func NewEnqueueWebhookLogic(ctx context.Context, svcCtx *svc.ServiceContext) *EnqueueWebhookLogic {
	return &EnqueueWebhookLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// EnqueueWebhook 按 (biz_type, order_no, event_type) 唯一幂等落库 t_notify_webhook_task，
// 随后同步尝试首次推送（超时受控），推送失败自动转入阶梯退避等待重试，绝不阻塞主账务链路。
func (l *EnqueueWebhookLogic) EnqueueWebhook(in *pb.EnqueueWebhookReq) (*pb.EnqueueWebhookResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	eventType := strings.ToUpper(strings.TrimSpace(in.EventType))
	notifyURL := strings.TrimSpace(in.NotifyUrl)
	if in.BizType <= 0 || orderNo == "" || eventType == "" || in.MerchantId == 0 || notifyURL == "" {
		return nil, status.Error(codes.InvalidArgument, "biz_type, order_no, event_type, merchant_id and notify_url are required")
	}
	if err := httpx.ValidateOutboundURL(notifyURL, l.svcCtx.OutboundURLOpts); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid notify_url: %v", err)
	}

	// 幂等检查：相同 (biz_type, order_no, event_type) 已存在任务时直接返回原 notify_no
	existing, err := l.svcCtx.WebhookTaskModel.FindOneByBizTypeOrderNoEventType(l.ctx, int64(in.BizType), orderNo, eventType)
	if err == nil && existing != nil {
		return &pb.EnqueueWebhookResp{NotifyNo: existing.NotifyNo}, nil
	}
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "check existing webhook task: %v", err)
	}

	maxRetry := l.svcCtx.Config.Webhook.MaxRetryCount
	if maxRetry <= 0 {
		maxRetry = 8
	}
	signType := strings.TrimSpace(in.SignType)
	if l.svcCtx.RSAPrivateKey != nil {
		signType = dispatcher.SignTypeRSA2
	} else if signType == "" {
		signType = dispatcher.SignTypeHMACSHA256
	}
	notifyNo := l.svcCtx.IDGen.Next(idgen.PrefixNotifyWebhook)
	now := time.Now().UTC()

	task := &model.TNotifyWebhookTask{
		NotifyNo:        notifyNo,
		TraceId:         strings.TrimSpace(in.TraceId),
		BizType:         int64(in.BizType),
		EventType:       eventType,
		OrderNo:         orderNo,
		MerchantOrderNo: strings.TrimSpace(in.MerchantOrderNo),
		MerchantId:      int64(in.MerchantId),
		AppId:           int64(in.AppId),
		NotifyUrl:       notifyURL,
		SignType:        signType,
		PayloadJson:     sql.NullString{String: in.PayloadJson, Valid: in.PayloadJson != ""},
		Status:          int64(dispatcher.TaskStatusPending),
		MaxRetryCount:   int64(maxRetry),
		NextRetryAt:     now,
	}

	res, err := l.svcCtx.WebhookTaskModel.Insert(l.ctx, task)
	if err != nil {
		// 并发冲突兜底：若刚被另一协程插入，按唯一键回查直接幂等返回
		if dup, dupErr := l.svcCtx.WebhookTaskModel.FindOneByBizTypeOrderNoEventType(l.ctx, int64(in.BizType), orderNo, eventType); dupErr == nil && dup != nil {
			return &pb.EnqueueWebhookResp{NotifyNo: dup.NotifyNo}, nil
		}
		return nil, status.Errorf(codes.Internal, "insert webhook task failed: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		task.Id = id
	}

	// 异步触发首次投递（trigger_type=1）：立即返回避免慢商户 HTTP 超时反向拖垮 payin/payout/webhook 主链路
	DispatchWebhookAsync(l.svcCtx, task, 1, 0, task.TraceId)
	return &pb.EnqueueWebhookResp{NotifyNo: notifyNo}, nil
}
