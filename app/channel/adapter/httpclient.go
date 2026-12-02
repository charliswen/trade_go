package adapter

import (
	"context"
	"net/http"
	"time"

	"github.com/charliswen/trade_go/pkg/httpx"
	"github.com/charliswen/trade_go/pkg/payutil"
)

const (
	// DefaultHTTPTimeout 为上游通道请求默认超时时间（15 秒）。
	DefaultHTTPTimeout = httpx.DefaultTimeout
	// MaxResponseBodyBytes 限制单次上游常规响应体读取上限为 2MB。
	MaxResponseBodyBytes = httpx.DefaultMaxBodyBytes
	// DefaultLogPayloadLimit 限制落库脱敏报文单字段最大字符数。
	DefaultLogPayloadLimit = httpx.DefaultLogPayloadLimit
)

// NewHTTPClient 构造上游通道专用的安全 HTTP 客户端，底层复用 pkg/httpx.NewClient。
func NewHTTPClient(timeout time.Duration, egressProxy string) (*http.Client, error) {
	return httpx.NewClient(timeout, egressProxy)
}

// JSONRequest 描述一次标准化出站 JSON HTTP 请求。
type JSONRequest struct {
	Method   string            // HTTP 方法（默认 POST）
	URL      string            // 完整请求地址
	Endpoint string            // 用于审计日志的逻辑端点标识（为空时默认取 URL 路径）
	Headers  map[string]string // 自定义请求头（自动补充 Content-Type/Accept）
	Body     any               // 请求体对象或已编码的 []byte（可为 nil）
}

// JSONResult 封装一次出站 JSON HTTP 请求的原始响应与自动脱敏后的传输审计信息。
type JSONResult struct {
	HTTPStatus  int           // HTTP 状态码（网络层失败时为 0）
	Headers     http.Header   // 原始响应头
	RawBody     []byte        // 原始响应体（受 MaxResponseBodyBytes 上限保护）
	IsUncertain bool          // 遇到网络错误/超时或 HTTP >= 500 / 429 时为 true，调用方必须映射为 StatusUnknown
	Transport   TransportMeta // 自动测量耗时与脱敏后的传输审计元信息
}

// DoJSON 执行上游 JSON 请求，底层复用 pkg/httpx.DoJSON 并转换为通道标准 TransportMeta。
func DoJSON(ctx context.Context, client *http.Client, spec JSONRequest) (*JSONResult, error) {
	res, err := httpx.DoJSON(ctx, client, spec.Method, spec.URL, spec.Headers, spec.Body)
	if res == nil {
		return nil, err
	}
	endpoint := spec.Endpoint
	if endpoint == "" {
		endpoint = res.Endpoint
	}
	return &JSONResult{
		HTTPStatus:  res.StatusCode,
		Headers:     res.Headers,
		RawBody:     res.Body,
		IsUncertain: res.IsUncertain,
		Transport: TransportMeta{
			HTTPStatus:     res.StatusCode,
			UpstreamMs:     res.DurationMs,
			Endpoint:       endpoint,
			MaskedHeaders:  res.MaskedHeaders,
			MaskedRequest:  res.MaskedRequest,
			MaskedResponse: res.MaskedResponse,
		},
	}, err
}

// VerifyWebhookIP 校验回调来源 IP 是否命中白名单（支持 IPv4/IPv6 CIDR 与端口剥离），复用 pkg/payutil。
func VerifyWebhookIP(sourceIP, whitelistCSV string) bool {
	return payutil.VerifyIPWhitelist(sourceIP, whitelistCSV)
}

// DecodeJSONMap 使用 json.Number 精度安全地将回调或响应报文解码为通用 map，复用 pkg/httpx。
func DecodeJSONMap(raw []byte) (map[string]any, error) {
	return httpx.DecodeJSONMap(raw)
}

// MaskHeaders 对 HTTP 请求头执行脱敏并输出 JSON，复用 pkg/httpx。
func MaskHeaders(h http.Header) string {
	return httpx.MaskHeaders(h)
}

// MaskJSONBytes 对 JSON 报文递归脱敏并截断超大字段，复用 pkg/httpx。
func MaskJSONBytes(raw []byte) string {
	return httpx.MaskJSONBytes(raw)
}

// TruncateForLog 对过长日志文本执行截断保护，复用 pkg/httpx。
func TruncateForLog(s string, maxLen int) string {
	return httpx.TruncateForLog(s, maxLen)
}
