// Package dispatcher 实现商户异步 Webhook 回调的签名、HTTP 投递、成功回执判定与阶梯退避调度（纯标准库，易单测）。
package dispatcher

import (
	"bytes"
	"context"
	stdcrypto "crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"trade_go/pkg/httpx"
)

// 商户异步回调标准请求头常量。
const (
	HeaderNotifyNo     = "X-Notify-No"
	HeaderEventType    = "X-Event-Type"
	HeaderTimestamp    = "X-Timestamp"
	HeaderSignType     = "X-Sign-Type"
	HeaderKeyVersion   = "X-Key-Version"
	HeaderSignature    = "X-Signature"
	HeaderTraceID      = "X-Trace-Id"
	HeaderMockCallback = "X-Mock-Callback"
)

// 商户异步回调签名算法常量（生产环境统一使用平台非对称 RSA2 私钥回签，避免跨商户共享对称密钥）。
const (
	SignTypeRSA2       = "RSA2"
	SignTypeHMACSHA256 = "HMAC-SHA256"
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
	NotifyNo      string
	EventType     string
	TargetURL     string
	SignType      string
	KeyVersion    string          // 平台 RSA2 密钥版本号（如 v1，写入 X-Key-Version 供商户定位验签公钥）
	RSAPrivateKey *rsa.PrivateKey // 平台 RSA2 回签私钥（优先使用，彻底消除跨商户对称密钥共享风险）
	SignSecret    string          // 兼容开发/旧商户模式的对称 HMAC-SHA256 密钥
	Payload       []byte
	TraceID       string
	IsMock        bool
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

// HTTPDispatcher 负责带签名、SSRF 连接层阻断、超时控制与防大包截断地向商户回调地址发起 POST 推送。
type HTTPDispatcher struct {
	client  *http.Client
	urlOpts httpx.OutboundURLOptions
}

// NewHTTPDispatcher 创建默认开启严格 SSRF 防护与 HTTPS 约束的商户回调投递器（单次超时默认 8 秒）。
func NewHTTPDispatcher(timeout time.Duration) *HTTPDispatcher {
	return NewHTTPDispatcherWithOptions(timeout, httpx.OutboundURLOptions{
		AllowHTTP:           false,
		AllowPrivateNetwork: false,
	})
}

// NewHTTPDispatcherWithOptions 按指定的出站安全选项创建商户回调投递器（含 Dial 级防 DNS Rebinding 与禁重定向）。
func NewHTTPDispatcherWithOptions(timeout time.Duration, opts httpx.OutboundURLOptions) *HTTPDispatcher {
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	return &HTTPDispatcher{
		client:  httpx.NewSafeWebhookClient(timeout, opts),
		urlOpts: opts,
	}
}

// NewHTTPDispatcherWithClient 使用自定义 *http.Client 构造投递器（便于离线单测注入内存 RoundTripper，仍默认启用 URL 级 SSRF 校验）。
func NewHTTPDispatcherWithClient(client *http.Client) *HTTPDispatcher {
	if client == nil {
		return NewHTTPDispatcher(8 * time.Second)
	}
	return &HTTPDispatcher{
		client: client,
		urlOpts: httpx.OutboundURLOptions{
			AllowHTTP:           false,
			AllowPrivateNetwork: false,
		},
	}
}

// BuildSigningContent 构造商户回调统一待签明文："<timestamp>.<notify_no>.<payload>"。
func BuildSigningContent(timestamp, notifyNo string, payload []byte) []byte {
	buf := make([]byte, 0, len(timestamp)+len(notifyNo)+len(payload)+2)
	buf = append(buf, timestamp...)
	buf = append(buf, '.')
	buf = append(buf, notifyNo...)
	buf = append(buf, '.')
	buf = append(buf, payload...)
	return buf
}

// SignPayload 使用 HMAC-SHA256 对 "<timestamp>.<notify_no>.<payload>" 生成十六进制签名。
func SignPayload(secret, timestamp, notifyNo string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(BuildSigningContent(timestamp, notifyNo, payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// SignPayloadRSA2 使用平台 RSA2 私钥（SHA256WithRSA / PKCS#1 v1.5）对 "<timestamp>.<notify_no>.<payload>" 生成标准 Base64 签名。
func SignPayloadRSA2(privKey *rsa.PrivateKey, timestamp, notifyNo string, payload []byte) (string, error) {
	if privKey == nil {
		return "", errors.New("dispatcher: rsa private key is nil")
	}
	digest := sha256.Sum256(BuildSigningContent(timestamp, notifyNo, payload))
	sig, err := rsa.SignPKCS1v15(rand.Reader, privKey, stdcrypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("dispatcher: rsa2 sign failed: %w", err)
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

// VerifyPayloadRSA2 使用平台 RSA2 公钥校验商户收到的异步回调 Base64 签名。
func VerifyPayloadRSA2(pubKey *rsa.PublicKey, timestamp, notifyNo string, payload []byte, base64Sig string) error {
	if pubKey == nil {
		return errors.New("dispatcher: rsa public key is nil")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(base64Sig))
	if err != nil {
		return fmt.Errorf("dispatcher: decode base64 signature: %w", err)
	}
	digest := sha256.Sum256(BuildSigningContent(timestamp, notifyNo, payload))
	if err := rsa.VerifyPKCS1v15(pubKey, stdcrypto.SHA256, digest[:], sig); err != nil {
		return fmt.Errorf("dispatcher: invalid rsa2 signature: %w", err)
	}
	return nil
}

// Deliver 向目标商户地址发起一次异步回调 POST 请求，先执行 SSRF 安全校验，再按行业惯例判定是否投递成功。
func (d *HTTPDispatcher) Deliver(ctx context.Context, req DeliverRequest) DeliverResult {
	start := time.Now()
	targetURL := strings.TrimSpace(req.TargetURL)
	if targetURL == "" {
		return DeliverResult{
			ErrorMsg: "empty target notify_url",
		}
	}
	if err := httpx.ValidateOutboundURL(targetURL, d.urlOpts); err != nil {
		return DeliverResult{
			ErrorMsg: truncate(err.Error(), 480),
			CostMs:   time.Since(start).Milliseconds(),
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
	var sig string
	keyVer := strings.TrimSpace(req.KeyVersion)

	// 优先使用平台非对称 RSA2 私钥回签；仅当未注入 RSA2 私钥且显式提供对称密钥时退回 HMAC-SHA256
	if req.RSAPrivateKey != nil && (signType == "" || signType == SignTypeRSA2 || signType == "RSA-SHA256") {
		signType = SignTypeRSA2
		rsaSig, signErr := SignPayloadRSA2(req.RSAPrivateKey, ts, req.NotifyNo, req.Payload)
		if signErr != nil {
			return DeliverResult{
				ErrorMsg: truncate(signErr.Error(), 480),
				CostMs:   time.Since(start).Milliseconds(),
			}
		}
		sig = rsaSig
	} else {
		if signType == "" {
			signType = SignTypeHMACSHA256
		}
		if strings.TrimSpace(req.SignSecret) != "" {
			sig = SignPayload(req.SignSecret, ts, req.NotifyNo, req.Payload)
		}
	}

	httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	httpReq.Header.Set(HeaderNotifyNo, req.NotifyNo)
	httpReq.Header.Set(HeaderEventType, req.EventType)
	httpReq.Header.Set(HeaderTimestamp, ts)
	httpReq.Header.Set(HeaderSignType, signType)
	if keyVer != "" && signType == SignTypeRSA2 {
		httpReq.Header.Set(HeaderKeyVersion, keyVer)
	}
	if req.TraceID != "" {
		httpReq.Header.Set(HeaderTraceID, req.TraceID)
	}
	if req.IsMock {
		httpReq.Header.Set(HeaderMockCallback, "true")
	}
	if sig != "" {
		httpReq.Header.Set(HeaderSignature, sig)
	}

	headersSnapshot := fmt.Sprintf(`{"X-Notify-No":%q,"X-Event-Type":%q,"X-Timestamp":%q,"X-Sign-Type":%q,"X-Key-Version":%q,"X-Mock-Callback":%q}`,
		req.NotifyNo, req.EventType, ts, signType, keyVer, strconv.FormatBool(req.IsMock))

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
