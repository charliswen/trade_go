package logic

import (
	"context"
	"database/sql"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/notify/dispatcher"
	"trade_go/app/notify/model"
	"trade_go/app/notify/rpc/internal/svc"
)

// DeliverWebhookTask 执行一次商户 Webhook 实际 HTTP 投递，写入 t_notify_webhook_log 投递明细，
// 并按结果推进 t_notify_webhook_task 状态（成功 / 阶梯退避等待重试 / 死信）。
// triggerType: 1=首次自动; 2=阶梯重试; 3=运营人工补发; 4=商户后台自助补发。
func DeliverWebhookTask(ctx context.Context, svcCtx *svc.ServiceContext, task *model.TNotifyWebhookTask, triggerType int32, operatorID uint64, traceID string) dispatcher.DeliverResult {
	now := time.Now().UTC()
	if traceID == "" {
		traceID = task.TraceId
	}

	signType := task.SignType
	if svcCtx.RSAPrivateKey != nil {
		signType = dispatcher.SignTypeRSA2
	}
	res := svcCtx.Dispatcher.Deliver(ctx, dispatcher.DeliverRequest{
		NotifyNo:      task.NotifyNo,
		EventType:     task.EventType,
		TargetURL:     task.NotifyUrl,
		SignType:      signType,
		KeyVersion:    svcCtx.PlatformKeyVersion,
		RSAPrivateKey: svcCtx.RSAPrivateKey,
		SignSecret:    svcCtx.Config.Webhook.SignSecret,
		Payload:       []byte(task.PayloadJson.String),
		TraceID:       traceID,
		IsMock:        false,
	})

	isManual := triggerType == 3 || triggerType == 4
	if isManual {
		task.ManualResendCount++
	} else {
		task.RetryCount++
	}
	attemptNo := task.RetryCount + task.ManualResendCount
	if attemptNo <= 0 {
		attemptNo = 1
	}

	var isSuccInt int64
	if res.IsSuccess {
		isSuccInt = 1
	}
	_, logErr := svcCtx.WebhookLogModel.Insert(ctx, &model.TNotifyWebhookLog{
		TaskId:         task.Id,
		NotifyNo:       task.NotifyNo,
		OrderNo:        task.OrderNo,
		MerchantId:     task.MerchantId,
		AttemptNo:      attemptNo,
		TriggerType:    int64(triggerType),
		OperatorId:     int64(operatorID),
		RequestUrl:     task.NotifyUrl,
		RequestHeaders: sql.NullString{String: res.HeadersJSON, Valid: res.HeadersJSON != ""},
		HttpStatus:     int64(res.HTTPStatus),
		ResponseBody:   sql.NullString{String: res.ResponseBody, Valid: res.ResponseBody != ""},
		IsSuccess:      isSuccInt,
		ErrorMsg:       res.ErrorMsg,
		CostMs:         maxInt64(res.CostMs, 0),
		TraceId:        traceID,
	})
	if logErr != nil {
		logx.WithContext(ctx).Errorf("insert t_notify_webhook_log failed notify_no=%s: %v", task.NotifyNo, logErr)
	}

	task.LastHttpStatus = int64(res.HTTPStatus)
	task.LastResponseBody = truncateStr(res.ResponseBody, 500)
	task.LastError = truncateStr(res.ErrorMsg, 500)

	if res.IsSuccess {
		task.Status = int64(dispatcher.TaskStatusSucceeded)
		task.SucceededAt = sql.NullTime{Time: now, Valid: true}
	} else if !isManual && task.RetryCount >= task.MaxRetryCount {
		task.Status = int64(dispatcher.TaskStatusDeadLetter)
	} else if isManual && task.Status == int64(dispatcher.TaskStatusDeadLetter) {
		// 人工补发死信任务失败时保持死信态，避免无限进入自动重试
		task.Status = int64(dispatcher.TaskStatusDeadLetter)
	} else {
		task.Status = int64(dispatcher.TaskStatusWaitingRetry)
		task.NextRetryAt = now.Add(dispatcher.NextRetryDelay(int(task.RetryCount)))
	}

	if err := svcCtx.WebhookTaskModel.Update(ctx, task); err != nil {
		logx.WithContext(ctx).Errorf("update t_notify_webhook_task failed notify_no=%s: %v", task.NotifyNo, err)
	}
	return res
}

// RunRetryBatch 扫描到期未完成的商户 Webhook 任务（status IN (1,4) AND next_retry_at <= UTC_TIMESTAMP()），
// 执行阶梯重试并刷新任务状态。
func RunRetryBatch(ctx context.Context, svcCtx *svc.ServiceContext, batchSize int) int {
	if batchSize <= 0 {
		batchSize = 50
	}
	var ids []int64
	err := svcCtx.DB.QueryRowsCtx(ctx, &ids,
		"SELECT `id` FROM `t_notify_webhook_task` WHERE `status` IN (1, 4) AND `next_retry_at` <= UTC_TIMESTAMP() ORDER BY `next_retry_at` ASC LIMIT ?",
		batchSize,
	)
	if err != nil || len(ids) == 0 {
		return 0
	}
	processed := 0
	for _, id := range ids {
		task, err := svcCtx.WebhookTaskModel.FindOne(ctx, id)
		if err != nil || task == nil {
			continue
		}
		if task.Status != int64(dispatcher.TaskStatusPending) && task.Status != int64(dispatcher.TaskStatusWaitingRetry) {
			continue
		}
		DeliverWebhookTask(ctx, svcCtx, task, 2, 0, task.TraceId)
		processed++
	}
	return processed
}

func maxInt64(v, floor int64) int64 {
	if v < floor {
		return floor
	}
	return v
}

func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
