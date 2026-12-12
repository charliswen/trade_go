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

// EnqueueWebhookLogic 负责按业务域幂等创建商户异步 Webhook 通知任务并异步触发首次投递。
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

// EnqueueWebhook 按业务类型路由至代收域（t_notify_payin_task）或代付域（t_notify_payout_task）唯一幂等落库，
// 随后通过异步并发池尝试首次推送，失败自动转入对应域独立阶梯重试队列。提现不开放回调通知。
func (l *EnqueueWebhookLogic) EnqueueWebhook(in *pb.EnqueueWebhookReq) (*pb.EnqueueWebhookResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	eventType := strings.ToUpper(strings.TrimSpace(in.EventType))
	notifyURL := strings.TrimSpace(in.NotifyUrl)
	if in.BizType <= 0 || orderNo == "" || eventType == "" || in.MerchantId == 0 || notifyURL == "" {
		return nil, status.Error(codes.InvalidArgument, "biz_type, order_no, event_type, merchant_id and notify_url are required")
	}
	domain, supported := dispatcher.ResolveDomainByBizType(in.BizType)
	if !supported {
		return nil, status.Errorf(codes.InvalidArgument, "unsupported webhook biz_type %d (only payin/refund/dispute and payout are enabled)", in.BizType)
	}
	if err := httpx.ValidateOutboundURL(notifyURL, l.svcCtx.OutboundURLOpts); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid notify_url: %v", err)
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

	now := time.Now().UTC()
	var taskRec *webhookTaskRecord
	if domain == dispatcher.BizDomainPayout {
		// 代付域幂等检查与落库（单号前缀 NO）
		existing, err := l.svcCtx.PayoutTaskModel.FindOneByBizTypeOrderNoEventType(l.ctx, int64(in.BizType), orderNo, eventType)
		if err == nil && existing != nil {
			return &pb.EnqueueWebhookResp{NotifyNo: existing.NotifyNo}, nil
		}
		if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "check existing payout webhook task: %v", err)
		}
		notifyNo := l.svcCtx.IDGen.Next(idgen.PrefixNotifyPayout)
		row := &model.TNotifyPayoutTask{
			NotifyNo:        notifyNo,
			TraceId:         strings.TrimSpace(in.TraceId),
			BizType:         int64(in.BizType),
			EventType:       eventType,
			OrderNo:         orderNo,
			MerchantOrderNo: strings.TrimSpace(in.MerchantOrderNo),
			MerchantId:      in.MerchantId,
			AppId:           in.AppId,
			NotifyUrl:       notifyURL,
			SignType:        signType,
			PayloadJson:     sql.NullString{String: in.PayloadJson, Valid: in.PayloadJson != ""},
			Status:          int64(dispatcher.TaskStatusPending),
			MaxRetryCount:   uint64(maxRetry),
			NextRetryAt:     now,
		}
		res, err := l.svcCtx.PayoutTaskModel.Insert(l.ctx, row)
		if err != nil {
			if dup, dupErr := l.svcCtx.PayoutTaskModel.FindOneByBizTypeOrderNoEventType(l.ctx, int64(in.BizType), orderNo, eventType); dupErr == nil && dup != nil {
				return &pb.EnqueueWebhookResp{NotifyNo: dup.NotifyNo}, nil
			}
			return nil, status.Errorf(codes.Internal, "insert payout webhook task failed: %v", err)
		}
		if id, idErr := res.LastInsertId(); idErr == nil && id > 0 {
			row.Id = uint64(id)
		}
		taskRec = fromPayoutTask(row)
	} else {
		// 代收域（代收/退款/预拒付/拒付）幂等检查与落库（单号前缀 NI）
		existing, err := l.svcCtx.PayinTaskModel.FindOneByBizTypeOrderNoEventType(l.ctx, int64(in.BizType), orderNo, eventType)
		if err == nil && existing != nil {
			return &pb.EnqueueWebhookResp{NotifyNo: existing.NotifyNo}, nil
		}
		if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "check existing payin webhook task: %v", err)
		}
		notifyNo := l.svcCtx.IDGen.Next(idgen.PrefixNotifyPayin)
		row := &model.TNotifyPayinTask{
			NotifyNo:        notifyNo,
			TraceId:         strings.TrimSpace(in.TraceId),
			BizType:         int64(in.BizType),
			EventType:       eventType,
			OrderNo:         orderNo,
			MerchantOrderNo: strings.TrimSpace(in.MerchantOrderNo),
			MerchantId:      in.MerchantId,
			AppId:           in.AppId,
			NotifyUrl:       notifyURL,
			SignType:        signType,
			PayloadJson:     sql.NullString{String: in.PayloadJson, Valid: in.PayloadJson != ""},
			Status:          int64(dispatcher.TaskStatusPending),
			MaxRetryCount:   uint64(maxRetry),
			NextRetryAt:     now,
		}
		res, err := l.svcCtx.PayinTaskModel.Insert(l.ctx, row)
		if err != nil {
			if dup, dupErr := l.svcCtx.PayinTaskModel.FindOneByBizTypeOrderNoEventType(l.ctx, int64(in.BizType), orderNo, eventType); dupErr == nil && dup != nil {
				return &pb.EnqueueWebhookResp{NotifyNo: dup.NotifyNo}, nil
			}
			return nil, status.Errorf(codes.Internal, "insert payin webhook task failed: %v", err)
		}
		if id, idErr := res.LastInsertId(); idErr == nil && id > 0 {
			row.Id = uint64(id)
		}
		taskRec = fromPayinTask(row)
	}

	// 异步触发首次投递（trigger_type=1）：立即返回避免慢商户 HTTP 超时反向拖垮 payin/payout/webhook 主链路
	DispatchWebhookAsync(l.svcCtx, taskRec, 1, 0, taskRec.TraceId)
	return &pb.EnqueueWebhookResp{NotifyNo: taskRec.NotifyNo}, nil
}
