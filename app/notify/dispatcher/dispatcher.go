// Package dispatcher 实现商户异步 Webhook 回调的签名、HTTP 投递、成功回执判定与阶梯退避调度（纯标准库，易单测）。
package dispatcher

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// 商户异步回调标准请求头常量。
const (
	HeaderNotifyNo     = "X-Notify-No"
	HeaderEventType    = "X-Event-Type"
	HeaderTimestamp    = "X-Timestamp"
	HeaderSignType     = "X-Sign-Type"
	HeaderSignature    = "X-Signature"
	HeaderTraceID      = "X-Trace-Id"
	HeaderMockCallback = "X-Mock-Callback"
)

// Webhook 任务状态常量（对应 t_notify_webhook_task.status）。
const (
	TaskStatusPending      int32 = 1 // 待发送
	TaskStatusSending      int32 = 2 // 发送中
	TaskStatusSucceeded    int32 = 3 // 投递成功
	TaskStatusWaitingRetry int32 = 4 // 等待重试
	TaskStatusDeadLetter   int32 = 5 // 死信失败
	TaskStatusClosed       int32 = 6 // 已人工关闭
)

// 阶梯重试退避间隔表（15s -> 30s -> 1m -> 5m -> 15m -> 30m -> 1h -> 2h）。
var defaultBackoffSchedule = []time.Duration{
	15 * time.Second,
	30 * time.Second,
	1 * time.Minute,
	5 * time.Minute,
	15 * time.Minute,
	30 * time.Minute,
	1 * time.Hour,
	2 * time.Hour,
}

// NextRetryDelay 返回第 retryCount 次失败后下一次重试的等待时间（retryCount 从 1 开始）。
func NextRetryDelay(retryCount int) time.Duration {
	if retryCount <= 0 {
		return defaultBackoffSchedule[0]
	}
	idx := retryCount - 1
	if idx >= len(defaultBackoffSchedule) {
		return defaultBackoffSchedule[len(defaultBackoffSchedule)-1]
	}
	return defaultBackoffSchedule[idx]
}

// DeliverRequest 描述一次商户 Webhook HTTP 投递请求。
type DeliverRequest struct {
	NotifyNo   string
	EventType  string
	TargetURL  string
	SignType   string
	SignSecret string
	Payload    []byte
	TraceID    string
	IsMock     bool
}

// DeliverResult 记录一次 HTTP 投递的响应状态码、耗时、回执判定结果与截断脱敏响应摘要。
type DeliverResult struct {
	HTTPStatus   int
	ResponseBody string
	IsSuccess    bool
	ErrorMsg     string
	CostMs       int64
	HeadersJSON  string
}

// HTTPDispatcher 负责带签名、超时控制与防大包截断地向商户回调地址发起 POST 推送。
type HTTPDispatcher struct {
	client *http.Client
}

// NewHTTPDispatcher 创建商户回调投递器（默认单次超时 8 秒，禁止自动跟随重定向上游防 SSRF 绕过）。
func NewHTTPDispatcher(timeout time.Duration) *HTTPDispatcher {
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	return &HTTPDispatcher{
		client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// NewHTTPDispatcherWithClient 使用自定义 *http.Client 构造投递器（便于离线单测注入内存 RoundTripper）。
func NewHTTPDispatcherWithClient(client *http.Client) *HTTPDispatcher {
	if client == nil {
		return NewHTTPDispatcher(8 * time.Second)
	}
	return &HTTPDispatcher{client: client}
}

// SignPayload 使用 HMAC-SHA256 对 "<timestamp>.<notify_no>.<payload>" 生成十六进制签名。
func SignPayload(secret, timestamp, notifyNo string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write([]byte(notifyNo))
	mac.Write([]byte("."))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// Deliver 向目标商户地址发起一次异步回调 POST 请求，并按行业惯例判定是否投递成功。
func (d *HTTPDispatcher) Deliver(ctx context.Context, req DeliverRequest) DeliverResult {
	start := time.Now()
	targetURL := strings.TrimSpace(req.TargetURL)
	if targetURL == "" {
		return DeliverResult{
			ErrorMsg: "empty target notify_url",
		}
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(req.Payload))
	if err != nil {
		return DeliverResult{
			ErrorMsg: fmt.Sprintf("build request failed: %v", err),
			CostMs:   time.Since(start).Milliseconds(),
		}
	}

	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	signType := strings.ToUpper(strings.TrimSpace(req.SignType))
	if signType == "" {
		signType = "HMAC-SHA256"
	}
	httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	httpReq.Header.Set(HeaderNotifyNo, req.NotifyNo)
	httpReq.Header.Set(HeaderEventType, req.EventType)
	httpReq.Header.Set(HeaderTimestamp, ts)
	httpReq.Header.Set(HeaderSignType, signType)
	if req.TraceID != "" {
		httpReq.Header.Set(HeaderTraceID, req.TraceID)
	}
	if req.IsMock {
		httpReq.Header.Set(HeaderMockCallback, "true")
	}
	if strings.TrimSpace(req.SignSecret) != "" {
		sig := SignPayload(req.SignSecret, ts, req.NotifyNo, req.Payload)
		httpReq.Header.Set(HeaderSignature, sig)
	}

	headersSnapshot := fmt.Sprintf(`{"X-Notify-No":%q,"X-Event-Type":%q,"X-Timestamp":%q,"X-Sign-Type":%q,"X-Mock-Callback":%q}`,
		req.NotifyNo, req.EventType, ts, signType, strconv.FormatBool(req.IsMock))

	resp, err := d.client.Do(httpReq)
	costMs := time.Since(start).Milliseconds()
	if err != nil {
		return DeliverResult{
			ErrorMsg:    truncate(err.Error(), 480),
			CostMs:      costMs,
			HeadersJSON: headersSnapshot,
		}
	}
	defer resp.Body.Close()

	// 限制读取最多 4KB 响应体防内存放大，并截断至 500 字符落库
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	respText := truncate(strings.TrimSpace(string(rawResp)), 500)
	ok := IsAckSuccess(resp.StatusCode, respText)
	errMsg := ""
	if !ok {
		errMsg = fmt.Sprintf("merchant webhook rejected: http_status=%d body=%s", resp.StatusCode, truncate(respText, 200))
	}
	return DeliverResult{
		HTTPStatus:   resp.StatusCode,
		ResponseBody: respText,
		IsSuccess:    ok,
		ErrorMsg:     errMsg,
		CostMs:       costMs,
		HeadersJSON:  headersSnapshot,
	}
}

// IsAckSuccess 判断商户回调响应是否确认接收成功：
// 必须返回 HTTP 2xx，且响应体为空或包含 SUCCESS / OK / RECEIVED / "code":0 / "code":"0" / "success":true。
func IsAckSuccess(statusCode int, body string) bool {
	if statusCode < 200 || statusCode >= 300 {
		return false
	}
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return true
	}
	upper := strings.ToUpper(trimmed)
	if upper == "SUCCESS" || upper == "OK" || upper == "RECEIVED" || upper == "TRUE" {
		return true
	}
	if strings.Contains(upper, `"SUCCESS"`) || strings.Contains(upper, `"OK"`) ||
		strings.Contains(upper, `"SUCCESS":TRUE`) || strings.Contains(upper, `"CODE":0`) ||
		strings.Contains(upper, `"CODE":"0"`) || strings.Contains(upper, `"STATUS":"SUCCESS"`) {
		return true
	}
	return false
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
