package logic

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/im/rpc/internal/svc"
	"trade_go/pkg/httpx"
)

// imRetryBackoffSchedule 定义 IM 告警消息失败后的阶梯退避时长（30s -> 1m -> 5m -> 15m -> 30m）。
var imRetryBackoffSchedule = []time.Duration{
	30 * time.Second,
	1 * time.Minute,
	5 * time.Minute,
	15 * time.Minute,
	30 * time.Minute,
}

func imNextRetryDelay(retryCount int64) time.Duration {
	if retryCount <= 1 {
		return imRetryBackoffSchedule[0]
	}
	idx := int(retryCount - 1)
	if idx >= len(imRetryBackoffSchedule) {
		return imRetryBackoffSchedule[len(imRetryBackoffSchedule)-1]
	}
	return imRetryBackoffSchedule[idx]
}

// RunIMRetryBatch 扫描到期未完成（status IN (1:待发送, 3:等待重试)）的 IM 消息任务，
// 通过 SSRF 安全 HTTPClient 重试投递并按阶梯退避推进状态（超限转入 status=4 发送失败）。
func RunIMRetryBatch(ctx context.Context, svcCtx *svc.ServiceContext, batchSize, maxRetry int) int {
	if svcCtx == nil || svcCtx.DB == nil {
		return 0
	}
	if batchSize <= 0 {
		batchSize = 50
	}
	if maxRetry <= 0 {
		maxRetry = 5
	}
	var ids []int64
	if err := svcCtx.DB.QueryRowsCtx(ctx, &ids,
		"SELECT `id` FROM `t_im_message_task` WHERE `status` IN (1, 3) AND `next_retry_at` <= UTC_TIMESTAMP() ORDER BY `next_retry_at` ASC LIMIT ?",
		batchSize,
	); err != nil || len(ids) == 0 {
		return 0
	}

	processed := 0
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		task, err := svcCtx.MessageTaskModel.FindOne(ctx, id)
		if err != nil || task == nil || (task.Status != 1 && task.Status != 3) {
			continue
		}
		grp, gErr := svcCtx.GroupModel.FindOne(ctx, task.GroupId)
		if gErr != nil || grp == nil || grp.Status != 1 {
			continue
		}
		bot, bErr := svcCtx.BotModel.FindOne(ctx, grp.BotId)
		if bErr != nil || bot == nil || bot.Status != 1 || strings.TrimSpace(bot.WebhookUrl) == "" {
			continue
		}

		now := time.Now().UTC().Truncate(time.Second)
		if urlErr := httpx.ValidateOutboundURL(bot.WebhookUrl, svcCtx.OutboundURLOpts); urlErr != nil {
			task.RetryCount++
			task.LastError = truncateStr(urlErr.Error(), 500)
			if int(task.RetryCount) >= maxRetry {
				task.Status = 4 // 4: 发送失败
			} else {
				task.Status = 3 // 3: 等待重试
				task.NextRetryAt = now.Add(imNextRetryDelay(task.RetryCount))
			}
			_ = svcCtx.MessageTaskModel.Update(ctx, task)
			processed++
			continue
		}

		payload, _ := json.Marshal(map[string]any{
			"msg_no":     task.MsgNo,
			"scene_code": task.SceneCode,
			"severity":   task.Severity,
			"chat_id":    task.ExternalChatId,
			"biz_ref_no": task.BizRefNo,
			"title":      task.Title,
			"content":    task.Content.String,
		})
		reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodPost, bot.WebhookUrl, bytes.NewReader(payload))
		if reqErr != nil {
			cancel()
			continue
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		resp, doErr := svcCtx.HTTPClient.Do(req)
		cancel()

		if doErr != nil {
			task.RetryCount++
			task.LastError = truncateStr(doErr.Error(), 500)
			if int(task.RetryCount) >= maxRetry {
				task.Status = 4
			} else {
				task.Status = 3
				task.NextRetryAt = now.Add(imNextRetryDelay(task.RetryCount))
			}
		} else {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				task.Status = 2 // 2: 已发送
				task.SentAt = sql.NullTime{Time: now, Valid: true}
				task.LastError = ""
			} else {
				task.RetryCount++
				task.LastError = truncateStr(fmt.Sprintf("http %d: %s", resp.StatusCode, string(body)), 500)
				if int(task.RetryCount) >= maxRetry {
					task.Status = 4
				} else {
					task.Status = 3
					task.NextRetryAt = now.Add(imNextRetryDelay(task.RetryCount))
				}
			}
		}
		_ = svcCtx.MessageTaskModel.Update(ctx, task)
		processed++
	}
	return processed
}

// StartIMRetryLoop 启动 im-rpc 后台失败消息退避重试协程。
func StartIMRetryLoop(ctx context.Context, svcCtx *svc.ServiceContext, interval time.Duration, batchSize, maxRetry int) func() {
	if interval <= 0 {
		return func() {}
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				if n := RunIMRetryBatch(runCtx, svcCtx, batchSize, maxRetry); n > 0 {
					logx.Infof("im retry batch processed=%d", n)
				}
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
