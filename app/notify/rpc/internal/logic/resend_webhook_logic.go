package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/notify/model"
	"trade_go/app/notify/rpc/internal/svc"
	"trade_go/app/notify/rpc/pb"
)

// ResendWebhookLogic 负责运营后台或商户门户人工触发正式 Webhook 补发。
type ResendWebhookLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewResendWebhookLogic 创建人工补发 Webhook 处理器。
func NewResendWebhookLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ResendWebhookLogic {
	return &ResendWebhookLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ResendWebhook 根据 notify_no 查找历史任务并立即执行一次人工补发，记录独立投递日志与补发次数。
func (l *ResendWebhookLogic) ResendWebhook(in *pb.ResendWebhookReq) (*pb.ResendWebhookResp, error) {
	notifyNo := strings.TrimSpace(in.NotifyNo)
	if notifyNo == "" {
		return nil, status.Error(codes.InvalidArgument, "notify_no is required")
	}

	task, err := l.svcCtx.WebhookTaskModel.FindOneByNotifyNo(l.ctx, notifyNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "webhook task %q not found", notifyNo)
		}
		return nil, status.Errorf(codes.Internal, "query webhook task: %v", err)
	}
	if in.MerchantId > 0 && uint64(task.MerchantId) != in.MerchantId {
		// 严格按商户归属隔离，不泄露他人通知任务存在性
		return nil, status.Errorf(codes.NotFound, "webhook task %q not found", notifyNo)
	}

	triggerType := in.TriggerType
	if triggerType != 3 && triggerType != 4 {
		triggerType = 3 // 默认归类为运营人工补发
	}
	res := DeliverWebhookTask(l.ctx, l.svcCtx, task, triggerType, in.OperatorId, strings.TrimSpace(in.TraceId))
	return &pb.ResendWebhookResp{Accepted: res.IsSuccess}, nil
}
