package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const defaultTelegramAPIBaseURL = "https://api.telegram.org"

// FormatTelegramText 拼装 Telegram 纯文本通知内容。
func FormatTelegramText(title, content string) string {
	t := strings.TrimSpace(title)
	c := strings.TrimSpace(content)
	switch {
	case t != "" && c != "":
		return t + "\n\n" + c
	case t != "":
		return t
	default:
		return c
	}
}

// MaskSecret 对错误文本中的敏感密钥进行脱敏替换，避免 Token 写入数据库或日志。
func MaskSecret(raw, secret string) string {
	s := strings.TrimSpace(secret)
	if s == "" || raw == "" {
		return raw
	}
	return strings.ReplaceAll(raw, s, "***")
}

// DeliverTelegram 通过 Telegram Bot API (/bot<token>/sendMessage) 发送群消息并返回平台 message_id。
func DeliverTelegram(
	ctx context.Context,
	client *http.Client,
	baseURL string,
	botToken string,
	chatID string,
	title string,
	content string,
) (string, error) {
	token := strings.TrimSpace(botToken)
	if token == "" {
		return "", fmt.Errorf("telegram bot token is empty")
	}
	targetChatID := strings.TrimSpace(chatID)
	if targetChatID == "" {
		return "", fmt.Errorf("telegram chat_id is empty")
	}
	text := FormatTelegramText(title, content)
	if text == "" {
		return "", fmt.Errorf("telegram message text is empty")
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultTelegramAPIBaseURL
	}
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}

	payload, err := json.Marshal(map[string]any{
		"chat_id": targetChatID,
		"text":    text,
	})
	if err != nil {
		return "", fmt.Errorf("marshal telegram payload: %w", err)
	}

	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", base, token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("build telegram request: %s", MaskSecret(err.Error(), token))
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("telegram request failed: %s", MaskSecret(err.Error(), token))
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()

	var tgResp struct {
		OK          bool   `json:"ok"`
		ErrorCode   int    `json:"error_code"`
		Description string `json:"description"`
		Result      struct {
			MessageID int64 `json:"message_id"`
		} `json:"result"`
	}
	if unmarshalErr := json.Unmarshal(body, &tgResp); unmarshalErr != nil {
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return "", fmt.Errorf("decode telegram response: %s", MaskSecret(unmarshalErr.Error(), token))
		}
		return "", fmt.Errorf("telegram http %d: %s", resp.StatusCode, MaskSecret(string(body), token))
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !tgResp.OK {
		desc := strings.TrimSpace(tgResp.Description)
		if desc == "" {
			desc = string(body)
		}
		return "", fmt.Errorf("telegram http %d (code %d): %s", resp.StatusCode, tgResp.ErrorCode, MaskSecret(desc, token))
	}

	if tgResp.Result.MessageID > 0 {
		return strconv.FormatInt(tgResp.Result.MessageID, 10), nil
	}
	return "", nil
}
