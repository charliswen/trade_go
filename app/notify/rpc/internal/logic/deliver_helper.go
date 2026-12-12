package logic

import (
	"context"
	"database/sql"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/notify/dispatcher"
	"trade_go/app/notify/rpc/internal/svc"
	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/outbox"
)

// DeliverWebhookTask 执行一次商户 Webhook 实际 HTTP 投递，按业务域写入对应明细表
// （t_notify_payin_log 或 t_notify_payout_log），并按结果推进对应任务主表状态。
// triggerType: 1=首次自动; 2=阶梯重试; 3=运营人工补发; 4=商户后台自助补发。
func DeliverWebhookTask(ctx context.Context, svcCtx *svc.ServiceContext, task *webhookTaskRecord, triggerType int32, operatorID uint64, traceID string) dispatcher.DeliverResult {
	isManual := triggerType == 3 || triggerType == 4
	// 自动首推与阶梯重试必须先经数据库 CAS 原子抢占 SENDING(2)，防止多副本并发重推同一笔商户回调
	if !isManual {
		won, claimErr := claimTaskForSending(ctx, svcCtx, task)
		if claimErr != nil {
			logx.WithContext(ctx).Errorf("claim %s webhook task for sending failed notify_no=%s: %v", task.Domain, task.NotifyNo, claimErr)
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
	if attemptNo == 0 {
		attemptNo = 1
	}

	var isSuccInt int64
	if res.IsSuccess {
		isSuccInt = 1
	}
	logErr := insertLogEntry(ctx, svcCtx, task.Domain, webhookLogEntry{
		TaskId:         task.Id,
		NotifyNo:       task.NotifyNo,
		OrderNo:        task.OrderNo,
		MerchantId:     task.MerchantId,
		AttemptNo:      attemptNo,
		TriggerType:    int64(triggerType),
		OperatorId:     operatorID,
		RequestUrl:     task.NotifyUrl,
		RequestHeaders: sql.NullString{String: res.HeadersJSON, Valid: res.HeadersJSON != ""},
		HttpStatus:     int64(res.HTTPStatus),
		ResponseBody:   sql.NullString{String: res.ResponseBody, Valid: res.ResponseBody != ""},
		IsSuccess:      isSuccInt,
		ErrorMsg:       res.ErrorMsg,
		CostMs:         uint64(maxInt64(res.CostMs, 0)),
		TraceId:        traceID,
	})
	if logErr != nil {
		logx.WithContext(ctx).Errorf("insert %s webhook log failed notify_no=%s: %v", task.Domain, task.NotifyNo, logErr)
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

	if err := updateTaskRecord(ctx, svcCtx, task); err != nil {
		logx.WithContext(ctx).Errorf("update %s webhook task failed notify_no=%s: %v", task.Domain, task.NotifyNo, err)
	} else {
		// 先保存本地投递结果。跨域回写失败时由扫描任务补偿，无需再次发送商户 HTTP。
		syncOrderNotifyStatus(ctx, svcCtx, task, res.IsSuccess, traceID)
	}
	if enteredDeadLetter && svcCtx.DB != nil && svcCtx.IDGen != nil {
		_ = outbox.InsertSessionTx(ctx, svcCtx.DB, svcCtx.IDGen.Next("EV"), outbox.TopicNotifyWebhookDeadLetter, task.NotifyNo, map[string]any{
			"notify_no":        task.NotifyNo,
			"biz_domain":       task.Domain,
			"biz_type":         task.BizType,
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

// syncOrderNotifyStatus 将商户回调投递终态（成功=2 / 死信失败=3）通过域内 RPC 回写原订单表，保持数据库物理隔离。
func syncOrderNotifyStatus(ctx context.Context, svcCtx *svc.ServiceContext, task *webhookTaskRecord, succeeded bool, traceID string) {
	if svcCtx == nil || task == nil || task.OrderNo == "" {
		return
	}
	var targetStatus int32
	if succeeded {
		targetStatus = 2 // 2: 通知成功
	} else if task.Status == int64(dispatcher.TaskStatusDeadLetter) {
		targetStatus = 3 // 3: 通知失败
	} else {
		return
	}
	cbCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var table string
	var rpcErr error
	switch task.BizType {
	case 1:
		if svcCtx.PayinRpc == nil {
			return
		}
		table = "t_notify_payin_task"
		_, rpcErr = svcCtx.PayinRpc.UpdatePayinNotifyStatus(cbCtx, &payinpb.UpdatePayinNotifyStatusReq{
			OrderNo: task.OrderNo, NotifyStatus: targetStatus, NotifyNo: task.NotifyNo, TraceId: traceID,
		})
	case 2:
		if svcCtx.PayoutRpc == nil {
			return
		}
		table = "t_notify_payout_task"
		_, rpcErr = svcCtx.PayoutRpc.UpdatePayoutNotifyStatus(cbCtx, &payoutpb.UpdatePayoutNotifyStatusReq{
			OrderNo: task.OrderNo, NotifyStatus: targetStatus, NotifyNo: task.NotifyNo, TraceId: traceID,
		})
	default:
		return
	}
	if rpcErr != nil {
		logx.WithContext(ctx).Errorf("sync notify_status failed order_no=%s status=%d: %v", task.OrderNo, targetStatus, rpcErr)
	}
	if svcCtx.DB == nil {
		return
	}
	var dbErr error
	if rpcErr == nil {
		// 补发可能已经改变投递终态，只确认当前这次结果。
		_, dbErr = svcCtx.DB.ExecCtx(ctx, "UPDATE "+table+" SET synced_delivery_status=?, next_status_sync_at=NULL WHERE id=? AND status=?",
			task.Status, task.Id, task.Status)
	} else {
		_, dbErr = svcCtx.DB.ExecCtx(ctx, "UPDATE "+table+" SET next_status_sync_at=UTC_TIMESTAMP() + INTERVAL 30 SECOND WHERE id=? AND status=? AND synced_delivery_status<>?",
			task.Id, task.Status, task.Status)
	}
	if dbErr != nil {
		logx.WithContext(ctx).Errorf("record notify_status synchronization notify_no=%s: %v", task.NotifyNo, dbErr)
	}

}

// DispatchWebhookAsync 将首次商户回调投递交由受控并发池异步执行，彻底解耦上游交易主链路与慢商户 HTTP 耗时。
// 若并发信号量已打满，直接返回由后台独立域重试协程接管平滑退避重试，防止协程泄漏。
func DispatchWebhookAsync(svcCtx *svc.ServiceContext, task *webhookTaskRecord, triggerType int32, operatorID uint64, traceID string) {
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
		// 并发池背压：任务已落库为 PENDING 且 next_retry_at=now，由对应域重试协程自动接管
		logx.Infof("notify async dispatch pool saturated, deferring %s notify_no=%s to retry worker", task.Domain, task.NotifyNo)
	}
}

// RunPayinRetryBatch 独立扫描代收域（t_notify_payin_task）到期未完成或卡死超时的任务并执行阶梯重试。
func RunPayinRetryBatch(ctx context.Context, svcCtx *svc.ServiceContext, batchSize int) int {
	if batchSize <= 0 {
		batchSize = 50
	}
	ids, err := svcCtx.PayinTaskModel.FindDueTaskIDs(ctx, batchSize)
	if err != nil || len(ids) == 0 {
		return 0
	}
	processed := 0
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		task, err := svcCtx.PayinTaskModel.FindOne(ctx, id)
		if err != nil || task == nil {
			continue
		}
		DeliverWebhookTask(ctx, svcCtx, fromPayinTask(task), 2, 0, task.TraceId)
		processed++
	}
	return processed
}

// RunPayoutRetryBatch 独立扫描代付域（t_notify_payout_task）到期未完成或卡死超时的任务并执行阶梯重试。
func RunPayoutRetryBatch(ctx context.Context, svcCtx *svc.ServiceContext, batchSize int) int {
	if batchSize <= 0 {
		batchSize = 50
	}
	ids, err := svcCtx.PayoutTaskModel.FindDueTaskIDs(ctx, batchSize)
	if err != nil || len(ids) == 0 {
		return 0
	}
	processed := 0
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		task, err := svcCtx.PayoutTaskModel.FindOne(ctx, id)
		if err != nil || task == nil {
			continue
		}
		DeliverWebhookTask(ctx, svcCtx, fromPayoutTask(task), 2, 0, task.TraceId)
		processed++
	}
	return processed
}

// RunNotifyStatusSyncBatch 只重试订单状态回写，已完成的商户 HTTP 投递不会再次执行。
func RunNotifyStatusSyncBatch(ctx context.Context, svcCtx *svc.ServiceContext, bizType int64, batchSize int) {
	if svcCtx.DB == nil {
		return
	}
	if batchSize <= 0 {
		batchSize = 50
	}
	table := "t_notify_payin_task"
	if bizType == 2 {
		table = "t_notify_payout_task"
	}
	if (bizType == 1 && svcCtx.PayinRpc == nil) || (bizType == 2 && svcCtx.PayoutRpc == nil) {
		return
	}
	var tasks []struct {
		Id       uint64 `db:"id"`
		NotifyNo string `db:"notify_no"`
		OrderNo  string `db:"order_no"`
		BizType  int64  `db:"biz_type"`
		Status   int64  `db:"status"`
		TraceId  string `db:"trace_id"`
	}
	err := svcCtx.DB.QueryRowsCtx(ctx, &tasks, "SELECT id, notify_no, order_no, biz_type, status, trace_id FROM "+table+
		" WHERE biz_type=? AND status IN (?,?) AND synced_delivery_status<>status"+
		" AND (next_status_sync_at IS NULL OR next_status_sync_at<=UTC_TIMESTAMP()) ORDER BY id LIMIT ?",
		bizType, dispatcher.TaskStatusSucceeded, dispatcher.TaskStatusDeadLetter, batchSize)
	if err != nil {
		logx.WithContext(ctx).Errorf("scan webhook status synchronization table=%s: %v", table, err)
		return
	}
	for i := range tasks {
		if ctx.Err() != nil {
			return
		}
		row := tasks[i]
		task := &webhookTaskRecord{Id: row.Id, NotifyNo: row.NotifyNo, OrderNo: row.OrderNo, BizType: row.BizType, Status: row.Status, TraceId: row.TraceId}
		syncOrderNotifyStatus(ctx, svcCtx, task, task.Status == int64(dispatcher.TaskStatusSucceeded), task.TraceId)
	}
}

// RunRetryBatch 兼容保留的聚合入口：依次触发代收域与代付域各一轮到期任务重试。
func RunRetryBatch(ctx context.Context, svcCtx *svc.ServiceContext, batchSize int) int {
	return RunPayinRetryBatch(ctx, svcCtx, batchSize) + RunPayoutRetryBatch(ctx, svcCtx, batchSize)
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
