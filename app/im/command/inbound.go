package command

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// IM 平台编码常量（与 t_im_bot.im_platform 及 im.proto 对齐）。
const (
	PlatformTelegram int32 = 1
	PlatformLark     int32 = 2
	PlatformSlack    int32 = 3
	PlatformCustom   int32 = 4
)

// 各 IM 平台入站 Webhook 签名校验请求头常量。
const (
	HeaderTelegramSecretToken = "X-Telegram-Bot-Api-Secret-Token"
	HeaderLarkSignature       = "X-Lark-Signature"
	HeaderLarkTimestamp       = "X-Lark-Request-Timestamp"
	HeaderLarkNonce           = "X-Lark-Request-Nonce"
	HeaderSlackSignature      = "X-Slack-Signature"
	HeaderSlackTimestamp      = "X-Slack-Request-Timestamp"
	HeaderCustomSignature     = "X-IM-Signature"
	HeaderCustomTimestamp     = "X-IM-Timestamp"
)

// DefaultInboundMaxSkew 限制带时间戳的 IM 入站签名防重放窗口（±5 分钟）。
const DefaultInboundMaxSkew = 5 * time.Minute

var (
	// ErrInboundSignatureInvalid 表示入站 IM Webhook 验签失败、时间戳超窗或缺少配置密钥。
	ErrInboundSignatureInvalid = errors.New("im: invalid inbound webhook signature")
	// ErrInboundPayloadInvalid 表示入站 IM Webhook JSON 报文格式无法解析。
	ErrInboundPayloadInvalid = errors.New("im: invalid inbound webhook payload")
)

// InboundEvent 表示从 Telegram / Lark / Slack / Custom 原始入站 JSON 中解析出的标准化群消息事件。
type InboundEvent struct {
	ExternalChatID string
	ExternalMsgID  string
	SenderUserID   string
	SenderUsername string
	RawText        string
}

// SignLarkWebhook 按飞书事件回调 2.0 规范计算 SHA256(timestamp + nonce + secret + rawBody) 小写十六进制签名。
func SignLarkWebhook(secret, timestamp, nonce string, rawBody []byte) string {
	h := sha256.New()
	h.Write([]byte(timestamp))
	h.Write([]byte(nonce))
	h.Write([]byte(secret))
	h.Write(rawBody)
	return hex.EncodeToString(h.Sum(nil))
}

// SignSlackWebhook 按 Slack Events API 规范计算 "v0=" + hex(HMAC-SHA256(secret, "v0:<ts>:<rawBody>"))。
func SignSlackWebhook(secret, timestamp string, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v0:"))
	mac.Write([]byte(timestamp))
	mac.Write([]byte(":"))
	mac.Write(rawBody)
	return "v0=" + hex.EncodeToString(mac.Sum(nil))
}

// SignCustomWebhook 计算自定义 IM Webhook 签名：hex(HMAC-SHA256(secret, "<ts>.<rawBody>"))。
func SignCustomWebhook(secret, timestamp string, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(rawBody)
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyInboundSignature 按平台协议强制校验公网 IM 入站回调签名与防重放时间窗；
// 采用 fail-closed 策略：未配置 secret、缺失请求头、时间戳偏移超窗或签名不匹配一律拒绝。
func VerifyInboundSignature(platform int32, secret string, headers map[string]string, rawBody []byte, now time.Time) error {
	sec := strings.TrimSpace(secret)
	if sec == "" {
		return fmt.Errorf("%w: bot secret is not configured", ErrInboundSignatureInvalid)
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	switch platform {
	case PlatformTelegram:
		got := headerGet(headers, HeaderTelegramSecretToken)
		if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(sec)) != 1 {
			return fmt.Errorf("%w: telegram secret token mismatch", ErrInboundSignatureInvalid)
		}
		return nil

	case PlatformLark:
		ts := headerGet(headers, HeaderLarkTimestamp)
		nonce := headerGet(headers, HeaderLarkNonce)
		sig := strings.ToLower(headerGet(headers, HeaderLarkSignature))
		if ts == "" || nonce == "" || sig == "" {
			return fmt.Errorf("%w: missing lark signature headers", ErrInboundSignatureInvalid)
		}
		if err := checkTimestampSkew(ts, now, DefaultInboundMaxSkew); err != nil {
			return err
		}
		expected := SignLarkWebhook(sec, ts, nonce, rawBody)
		if subtle.ConstantTimeCompare([]byte(sig), []byte(expected)) != 1 {
			return fmt.Errorf("%w: lark signature mismatch", ErrInboundSignatureInvalid)
		}
		return nil

	case PlatformSlack:
		ts := headerGet(headers, HeaderSlackTimestamp)
		sig := strings.ToLower(headerGet(headers, HeaderSlackSignature))
		if ts == "" || sig == "" {
			return fmt.Errorf("%w: missing slack signature headers", ErrInboundSignatureInvalid)
		}
		if err := checkTimestampSkew(ts, now, DefaultInboundMaxSkew); err != nil {
			return err
		}
		expected := SignSlackWebhook(sec, ts, rawBody)
		if subtle.ConstantTimeCompare([]byte(sig), []byte(expected)) != 1 {
			return fmt.Errorf("%w: slack signature mismatch", ErrInboundSignatureInvalid)
		}
		return nil

	case PlatformCustom:
		ts := headerGet(headers, HeaderCustomTimestamp)
		sig := strings.ToLower(headerGet(headers, HeaderCustomSignature))
		if ts == "" || sig == "" {
			return fmt.Errorf("%w: missing custom im signature headers", ErrInboundSignatureInvalid)
		}
		if err := checkTimestampSkew(ts, now, DefaultInboundMaxSkew); err != nil {
			return err
		}
		expected := SignCustomWebhook(sec, ts, rawBody)
		if subtle.ConstantTimeCompare([]byte(sig), []byte(expected)) != 1 {
			return fmt.Errorf("%w: custom im signature mismatch", ErrInboundSignatureInvalid)
		}
		return nil

	default:
		return fmt.Errorf("%w: unsupported im platform %d", ErrInboundSignatureInvalid, platform)
	}
}

// ParseInboundPayload 解析 Telegram / Lark / Slack / Custom 入站 JSON 报文，提取群 ID、消息 ID、发送人与指令正文。
func ParseInboundPayload(platform int32, rawBody []byte) (*InboundEvent, error) {
	if len(strings.TrimSpace(string(rawBody))) == 0 {
		return nil, fmt.Errorf("%w: empty payload", ErrInboundPayloadInvalid)
	}
	switch platform {
	case PlatformTelegram:
		return parseTelegramPayload(rawBody)
	case PlatformLark:
		return parseLarkPayload(rawBody)
	case PlatformSlack:
		return parseSlackPayload(rawBody)
	case PlatformCustom:
		return parseCustomPayload(rawBody)
	default:
		return nil, fmt.Errorf("%w: unsupported im platform %d", ErrInboundPayloadInvalid, platform)
	}
}

func parseTelegramPayload(rawBody []byte) (*InboundEvent, error) {
	var body struct {
		UpdateID int64 `json:"update_id"`
		Message  *struct {
			MessageID int64  `json:"message_id"`
			Text      string `json:"text"`
			Chat      struct {
				ID int64 `json:"id"`
			} `json:"chat"`
			From struct {
				ID       int64  `json:"id"`
				Username string `json:"username"`
			} `json:"from"`
		} `json:"message"`
		CallbackQuery *struct {
			ID   string `json:"id"`
			Data string `json:"data"`
			From struct {
				ID       int64  `json:"id"`
				Username string `json:"username"`
			} `json:"from"`
			Message *struct {
				MessageID int64 `json:"message_id"`
				Chat      struct {
					ID int64 `json:"id"`
				} `json:"chat"`
			} `json:"message"`
		} `json:"callback_query"`
	}
	if err := json.Unmarshal(rawBody, &body); err != nil {
		return nil, fmt.Errorf("%w: telegram json: %v", ErrInboundPayloadInvalid, err)
	}
	if body.Message != nil && body.Message.Chat.ID != 0 {
		msgID := ""
		if body.Message.MessageID != 0 {
			msgID = strconv.FormatInt(body.Message.MessageID, 10)
		}
		uid := ""
		if body.Message.From.ID != 0 {
			uid = strconv.FormatInt(body.Message.From.ID, 10)
		}
		return &InboundEvent{
			ExternalChatID: strconv.FormatInt(body.Message.Chat.ID, 10),
			ExternalMsgID:  msgID,
			SenderUserID:   uid,
			SenderUsername: strings.TrimSpace(body.Message.From.Username),
			RawText:        strings.TrimSpace(body.Message.Text),
		}, nil
	}
	if body.CallbackQuery != nil && body.CallbackQuery.Message != nil && body.CallbackQuery.Message.Chat.ID != 0 {
		uid := ""
		if body.CallbackQuery.From.ID != 0 {
			uid = strconv.FormatInt(body.CallbackQuery.From.ID, 10)
		}
		return &InboundEvent{
			ExternalChatID: strconv.FormatInt(body.CallbackQuery.Message.Chat.ID, 10),
			ExternalMsgID:  strings.TrimSpace(body.CallbackQuery.ID),
			SenderUserID:   uid,
			SenderUsername: strings.TrimSpace(body.CallbackQuery.From.Username),
			RawText:        strings.TrimSpace(body.CallbackQuery.Data),
		}, nil
	}
	return nil, fmt.Errorf("%w: telegram message or callback_query missing chat.id", ErrInboundPayloadInvalid)
}

func parseLarkPayload(rawBody []byte) (*InboundEvent, error) {
	var body struct {
		Header struct {
			EventID string `json:"event_id"`
		} `json:"header"`
		Event struct {
			Sender struct {
				SenderID struct {
					OpenID  string `json:"open_id"`
					UserID  string `json:"user_id"`
					UnionID string `json:"union_id"`
				} `json:"sender_id"`
			} `json:"sender"`
			Message struct {
				MessageID string `json:"message_id"`
				ChatID    string `json:"chat_id"`
				Content   string `json:"content"`
			} `json:"message"`
		} `json:"event"`
	}
	if err := json.Unmarshal(rawBody, &body); err != nil {
		return nil, fmt.Errorf("%w: lark json: %v", ErrInboundPayloadInvalid, err)
	}
	chatID := strings.TrimSpace(body.Event.Message.ChatID)
	if chatID == "" {
		return nil, fmt.Errorf("%w: lark event.message.chat_id is required", ErrInboundPayloadInvalid)
	}
	rawText := strings.TrimSpace(body.Event.Message.Content)
	// 飞书文本消息 content 通常为内嵌 JSON 字符串 {"text":"/balance BRL"}
	var contentObj struct {
		Text string `json:"text"`
	}
	if strings.HasPrefix(rawText, "{") && json.Unmarshal([]byte(rawText), &contentObj) == nil && contentObj.Text != "" {
		rawText = strings.TrimSpace(contentObj.Text)
	}
	msgID := strings.TrimSpace(body.Event.Message.MessageID)
	if msgID == "" {
		msgID = strings.TrimSpace(body.Header.EventID)
	}
	senderID := strings.TrimSpace(body.Event.Sender.SenderID.UserID)
	if senderID == "" {
		senderID = strings.TrimSpace(body.Event.Sender.SenderID.OpenID)
	}
	return &InboundEvent{
		ExternalChatID: chatID,
		ExternalMsgID:  msgID,
		SenderUserID:   senderID,
		SenderUsername: strings.TrimSpace(body.Event.Sender.SenderID.OpenID),
		RawText:        rawText,
	}, nil
}

func parseSlackPayload(rawBody []byte) (*InboundEvent, error) {
	var body struct {
		EventID string `json:"event_id"`
		Event   struct {
			Channel     string `json:"channel"`
			User        string `json:"user"`
			Text        string `json:"text"`
			TS          string `json:"ts"`
			ClientMsgID string `json:"client_msg_id"`
		} `json:"event"`
	}
	if err := json.Unmarshal(rawBody, &body); err != nil {
		return nil, fmt.Errorf("%w: slack json: %v", ErrInboundPayloadInvalid, err)
	}
	chatID := strings.TrimSpace(body.Event.Channel)
	if chatID == "" {
		return nil, fmt.Errorf("%w: slack event.channel is required", ErrInboundPayloadInvalid)
	}
	msgID := strings.TrimSpace(body.Event.ClientMsgID)
	if msgID == "" {
		msgID = strings.TrimSpace(body.EventID)
	}
	if msgID == "" {
		msgID = strings.TrimSpace(body.Event.TS)
	}
	return &InboundEvent{
		ExternalChatID: chatID,
		ExternalMsgID:  msgID,
		SenderUserID:   strings.TrimSpace(body.Event.User),
		SenderUsername: strings.TrimSpace(body.Event.User),
		RawText:        strings.TrimSpace(body.Event.Text),
	}, nil
}

func parseCustomPayload(rawBody []byte) (*InboundEvent, error) {
	var body struct {
		ExternalChatID string `json:"external_chat_id"`
		ChatID         string `json:"chat_id"`
		ExternalMsgID  string `json:"external_msg_id"`
		MsgID          string `json:"msg_id"`
		SenderUserID   string `json:"sender_user_id"`
		SenderUsername string `json:"sender_username"`
		RawText        string `json:"raw_text"`
		Text           string `json:"text"`
	}
	if err := json.Unmarshal(rawBody, &body); err != nil {
		return nil, fmt.Errorf("%w: custom im json: %v", ErrInboundPayloadInvalid, err)
	}
	chatID := strings.TrimSpace(body.ExternalChatID)
	if chatID == "" {
		chatID = strings.TrimSpace(body.ChatID)
	}
	if chatID == "" {
		return nil, fmt.Errorf("%w: custom im chat_id is required", ErrInboundPayloadInvalid)
	}
	msgID := strings.TrimSpace(body.ExternalMsgID)
	if msgID == "" {
		msgID = strings.TrimSpace(body.MsgID)
	}
	rawText := strings.TrimSpace(body.RawText)
	if rawText == "" {
		rawText = strings.TrimSpace(body.Text)
	}
	return &InboundEvent{
		ExternalChatID: chatID,
		ExternalMsgID:  msgID,
		SenderUserID:   strings.TrimSpace(body.SenderUserID),
		SenderUsername: strings.TrimSpace(body.SenderUsername),
		RawText:        rawText,
	}, nil
}

func checkTimestampSkew(tsRaw string, now time.Time, maxSkew time.Duration) error {
	sec, err := strconv.ParseInt(strings.TrimSpace(tsRaw), 10, 64)
	if err != nil || sec <= 0 {
		return fmt.Errorf("%w: invalid signature timestamp", ErrInboundSignatureInvalid)
	}
	diff := now.Sub(time.Unix(sec, 0).UTC())
	if diff < 0 {
		diff = -diff
	}
	if diff > maxSkew {
		return fmt.Errorf("%w: signature timestamp expired", ErrInboundSignatureInvalid)
	}
	return nil
}

func headerGet(headers map[string]string, target string) string {
	if len(headers) == 0 {
		return ""
	}
	if v, ok := headers[target]; ok {
		return strings.TrimSpace(v)
	}
	for k, v := range headers {
		if strings.EqualFold(k, target) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
