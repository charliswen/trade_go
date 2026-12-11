package logic

import (
	"context"
	"database/sql"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/notify/dispatcher"
	"trade_go/app/notify/model"
	"trade_go/app/notify/rpc/internal/svc"
	"trade_go/pkg/outbox"
)

// DeliverWebhookTask 执行一次商户 Webhook 实际 HTTP 投递，写入 t_notify_webhook_log 投递明细，
// 并按结果推进 t_notify_webhook_task 状态（成功 / 阶梯退避等待重试 / 死信）。
// triggerType: 1=首次自动; 2=阶梯重试; 3=运营人工补发; 4=商户后台自助补发。
func DeliverWebhookTask(ctx context.Context, svcCtx *svc.ServiceContext, task *model.TNotifyWebhookTask, triggerType int32, operatorID uint64, traceID string) dispatcher.DeliverResult {
	isManual := triggerType == 3 || triggerType == 4
	// 自动首推与阶梯重试必须先经数据库 CAS 原子抢占 SENDING(2)，防止多副本并发重推同一笔商户回调
	if !isManual {
		won, claimErr := svcCtx.WebhookTaskModel.ClaimForSendingCAS(ctx, task)
		if claimErr != nil {
			logx.WithContext(ctx).Errorf("claim webhook task for sending failed notify_no=%s: %v", task.NotifyNo, claimErr)
			return dispatcher.DeliverResult{ErrorMsg: claimErr.Error()}
		}
		if !won {
			return dispatcher.DeliverResult{}
		}
		task.Status = int64(dispatcher.TaskStatusSending)
	}

	now := time.Now().UTC().Truncate(time.Second)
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

	enteredDeadLetter := false
	if res.IsSuccess {
		task.Status = int64(dispatcher.TaskStatusSucceeded)
		task.SucceededAt = sql.NullTime{Time: now, Valid: true}
	} else if !isManual && task.RetryCount >= task.MaxRetryCount {
		task.Status = int64(dispatcher.TaskStatusDeadLetter)
		enteredDeadLetter = true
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
	if enteredDeadLetter && svcCtx.DB != nil && svcCtx.IDGen != nil {
		_ = outbox.InsertSessionTx(ctx, svcCtx.DB, svcCtx.IDGen.Next("EV"), outbox.TopicNotifyWebhookDeadLetter, task.NotifyNo, map[string]any{
			"notify_no":        task.NotifyNo,
			"order_no":         task.OrderNo,
			"merchant_id":      task.MerchantId,
			"event_type":       task.EventType,
			"notify_url":       task.NotifyUrl,
			"last_http_status": task.LastHttpStatus,
			"last_error":       task.LastError,
			"retry_count":      task.RetryCount,
			"trace_id":         traceID,
			"occurred_at":      now.UTC().Format(time.RFC3339Nano),
		})
	}
	return res
}

// DispatchWebhookAsync 将首次商户回调投递交由受控并发池异步执行，彻底解耦上游交易主链路与慢商户 HTTP 耗时。
// 若并发信号量已打满，直接返回由后台 RunRetryBatch 接管平滑退避重试，防止协程泄漏。
func DispatchWebhookAsync(svcCtx *svc.ServiceContext, task *model.TNotifyWebhookTask, triggerType int32, operatorID uint64, traceID string) {
	if svcCtx == nil || task == nil {
		return
	}
	taskCopy := *task
	select {
	case svcCtx.AsyncSem <- struct{}{}:
		svcCtx.AsyncWG.Add(1)
		go func() {
			defer func() {
				<-svcCtx.AsyncSem
				svcCtx.AsyncWG.Done()
			}()
			timeout := time.Duration(svcCtx.Config.Webhook.HTTPTimeoutMs)*time.Millisecond + 3*time.Second
			if timeout < 5*time.Second {
				timeout = 11 * time.Second
			}
			bgCtx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			DeliverWebhookTask(bgCtx, svcCtx, &taskCopy, triggerType, operatorID, traceID)
		}()
	default:
		// 并发池背压：任务已落库为 PENDING 且 next_retry_at=now，由 RunRetryBatch 自动接管重试
		logx.Infof("notify async dispatch pool saturated, deferring notify_no=%s to retry worker", task.NotifyNo)
	}
}

// RunRetryBatch 扫描到期未完成（或旧实例宕机卡死超过 60s 的 SENDING）商户 Webhook 任务，
// 通过数据库 CAS 抢占执行阶梯重试并刷新任务状态。
func RunRetryBatch(ctx context.Context, svcCtx *svc.ServiceContext, batchSize int) int {
	if batchSize <= 0 {
		batchSize = 50
	}
	ids, err := svcCtx.WebhookTaskModel.FindDueTaskIDs(ctx, batchSize)
	if err != nil || len(ids) == 0 {
		return 0
	}
	processed := 0
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		task, err := svcCtx.WebhookTaskModel.FindOne(ctx, id)
		if err != nil || task == nil {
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
