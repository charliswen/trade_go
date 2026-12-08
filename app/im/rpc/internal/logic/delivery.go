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

	"trade_go/app/im/command"
	"trade_go/app/im/model"
	"trade_go/app/im/rpc/internal/svc"
	"trade_go/pkg/httpx"
)

// deliverTaskMessage 根据机器人配置选择 Webhook 推送或 Telegram Bot API 直连投递，并将最终状态回写 t_im_message_task。
func deliverTaskMessage(
	ctx context.Context,
	svcCtx *svc.ServiceContext,
	grp *model.TImGroup,
	task *model.TImMessageTask,
	now time.Time,
) {
	if grp == nil || task == nil {
		return
	}
	bot, bErr := svcCtx.BotModel.FindOne(ctx, grp.BotId)
	if bErr != nil || bot == nil || bot.Status != 1 {
		return
	}

	webhookURL := strings.TrimSpace(bot.WebhookUrl)
	if webhookURL != "" {
		deliverViaWebhook(ctx, svcCtx, grp, bot, task, webhookURL, now)
		return
	}

	// Telegram 机器人未填写 Webhook 时，自动使用加密保存的 Bot Token 直连 Telegram Bot API。
	if bot.ImPlatform == 1 && bot.SecretCiphertext.Valid && strings.TrimSpace(bot.SecretCiphertext.String) != "" {
		deliverViaTelegram(ctx, svcCtx, grp, bot, task, now)
	}
}

func deliverViaWebhook(
	ctx context.Context,
	svcCtx *svc.ServiceContext,
	grp *model.TImGroup,
	bot *model.TImBot,
	task *model.TImMessageTask,
	webhookURL string,
	now time.Time,
) {
	if urlErr := httpx.ValidateOutboundURL(webhookURL, svcCtx.OutboundURLOpts); urlErr != nil {
		markTaskRetry(ctx, svcCtx, task, urlErr.Error(), now)
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"msg_no":     task.MsgNo,
		"scene_code": task.SceneCode,
		"severity":   task.Severity,
		"chat_id":    grp.ExternalChatId,
		"biz_ref_no": task.BizRefNo,
		"title":      task.Title,
		"content":    task.Content.String,
	})
	client, cErr := selectOutboundClient(svcCtx, bot.ProxyUrl)
	if cErr != nil {
		markTaskRetry(ctx, svcCtx, task, cErr.Error(), now)
		return
	}
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(payload))
	if reqErr != nil {
		markTaskRetry(ctx, svcCtx, task, reqErr.Error(), now)
		return
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, doErr := client.Do(req)
	if doErr != nil {
		markTaskRetry(ctx, svcCtx, task, doErr.Error(), now)
		return
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	_ = resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		markTaskSent(ctx, svcCtx, task, "")
		return
	}
	markTaskRetry(ctx, svcCtx, task, fmt.Sprintf("http %d: %s", resp.StatusCode, string(body)), now)
}

func deliverViaTelegram(
	ctx context.Context,
	svcCtx *svc.ServiceContext,
	grp *model.TImGroup,
	bot *model.TImBot,
	task *model.TImMessageTask,
	now time.Time,
) {
	rawToken, decErr := svcCtx.AEAD.Decrypt(bot.SecretCiphertext.String)
	if decErr != nil {
		markTaskRetry(ctx, svcCtx, task, fmt.Sprintf("decrypt bot token: %v", decErr), now)
		return
	}
	token := strings.TrimSpace(string(rawToken))
	if token == "" {
		markTaskRetry(ctx, svcCtx, task, "telegram bot token is empty", now)
		return
	}

	client, cErr := selectOutboundClient(svcCtx, bot.ProxyUrl)
	if cErr != nil {
		markTaskRetry(ctx, svcCtx, task, command.MaskSecret(cErr.Error(), token), now)
		return
	}
	baseURL := strings.TrimSpace(svcCtx.Config.TelegramAPIBaseURL)
	if baseURL != "" {
		if urlErr := httpx.ValidateOutboundURL(baseURL, svcCtx.OutboundURLOpts); urlErr != nil {
			markTaskRetry(ctx, svcCtx, task, command.MaskSecret(urlErr.Error(), token), now)
			return
		}
	}

	extMsgID, sendErr := command.DeliverTelegram(
		ctx,
		client,
		baseURL,
		token,
		grp.ExternalChatId,
		task.Title,
		task.Content.String,
	)
	if sendErr != nil {
		markTaskRetry(ctx, svcCtx, task, command.MaskSecret(sendErr.Error(), token), now)
		return
	}
	markTaskSent(ctx, svcCtx, task, extMsgID)
}

func selectOutboundClient(svcCtx *svc.ServiceContext, proxyURL string) (*http.Client, error) {
	if trimmed := strings.TrimSpace(proxyURL); trimmed != "" {
		return httpx.NewClient(8*time.Second, trimmed)
	}
	return svcCtx.HTTPClient, nil
}

func markTaskSent(ctx context.Context, svcCtx *svc.ServiceContext, task *model.TImMessageTask, externalMsgID string) {
	task.Status = 2 // 2: 已发送
	task.ExternalMsgId = truncateStr(strings.TrimSpace(externalMsgID), 120)
	task.LastError = ""
	task.SentAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
	_ = svcCtx.MessageTaskModel.Update(ctx, task)
}

func markTaskRetry(ctx context.Context, svcCtx *svc.ServiceContext, task *model.TImMessageTask, errMsg string, now time.Time) {
	task.Status = 3 // 3: 等待重试
	task.RetryCount = 1
	task.LastError = truncateStr(strings.TrimSpace(errMsg), 500)
	task.NextRetryAt = now.Add(30 * time.Second)
	_ = svcCtx.MessageTaskModel.Update(ctx, task)
}
