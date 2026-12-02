package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/charliswen/trade_go/pkg/mask"
)

const (
	// DefaultHTTPTimeout 为上游通道请求默认超时时间（15 秒）。
	DefaultHTTPTimeout = 15 * time.Second
	// MaxResponseBodyBytes 限制单次上游响应体读取上限为 2MB，防止异常大报文打满内存。
	MaxResponseBodyBytes = 2 << 20
	// DefaultLogPayloadLimit 限制落库脱敏报文单字段最大字符数，避免大体积 Base64 回执撑爆日志表。
	DefaultLogPayloadLimit = 16384
)

// NewHTTPClient 构造上游通道专用的安全 HTTP 客户端，统一配置连接池、强制超时与可选出站代理。
// egressProxy 支持 http://、https://、socks5://、socks5h:// 协议；为空时直连。
func NewHTTPClient(timeout time.Duration, egressProxy string) (*http.Client, error) {
	if timeout <= 0 {
		timeout = DefaultHTTPTimeout
	}
	tr := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   minDuration(timeout, 10*time.Second),
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   minDuration(timeout, 10*time.Second),
		ExpectContinueTimeout: 1 * time.Second,
	}

	proxyRaw := strings.TrimSpace(egressProxy)
	if proxyRaw != "" {
		u, err := url.Parse(proxyRaw)
		if err != nil {
			return nil, fmt.Errorf("adapter: invalid egress proxy %q: %w", proxyRaw, err)
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https", "socks5", "socks5h":
			tr.Proxy = http.ProxyURL(u)
		default:
			return nil, fmt.Errorf("adapter: unsupported egress proxy scheme %q", u.Scheme)
		}
	}

	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}, nil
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
	IsUncertain bool          // 遇到网络错误/超时或 HTTP >= 500 时为 true，调用方必须映射为 StatusUnknown
	Transport   TransportMeta // 自动测量耗时与脱敏后的传输审计元信息
}

// DoJSON 执行上游 JSON 请求，自动完成超时控制、T2->T3 耗时采集、2MB 响应体保护、
// 请求/响应敏感字段脱敏，并对网络异常和 5xx 统一打标 IsUncertain=true（严禁直接判为终态失败）。
func DoJSON(ctx context.Context, client *http.Client, spec JSONRequest) (*JSONResult, error) {
	if client == nil {
		var err error
		client, err = NewHTTPClient(DefaultHTTPTimeout, "")
		if err != nil {
			return nil, err
		}
	}
	method := strings.ToUpper(strings.TrimSpace(spec.Method))
	if method == "" {
		method = http.MethodPost
	}
	if strings.TrimSpace(spec.URL) == "" {
		return nil, fmt.Errorf("%w: empty request url", ErrInvalidRequest)
	}

	var reqBytes []byte
	switch b := spec.Body.(type) {
	case nil:
	case []byte:
		reqBytes = b
	case string:
		reqBytes = []byte(b)
	default:
		var err error
		reqBytes, err = json.Marshal(b)
		if err != nil {
			return nil, fmt.Errorf("adapter: marshal request body: %w", err)
		}
	}

	var bodyReader io.Reader
	if len(reqBytes) > 0 {
		bodyReader = bytes.NewReader(reqBytes)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, spec.URL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("adapter: build http request: %w", err)
	}
	if len(reqBytes) > 0 {
		httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	httpReq.Header.Set("Accept", "application/json")
	for k, v := range spec.Headers {
		httpReq.Header.Set(k, v)
	}

	endpoint := strings.TrimSpace(spec.Endpoint)
	if endpoint == "" {
		if u, parseErr := url.Parse(spec.URL); parseErr == nil {
			endpoint = u.Path
		} else {
			endpoint = spec.URL
		}
	}

	meta := TransportMeta{
		Endpoint:      endpoint,
		MaskedHeaders: MaskHeaders(httpReq.Header),
		MaskedRequest: MaskJSONBytes(reqBytes),
	}

	start := time.Now()
	resp, callErr := client.Do(httpReq)
	meta.UpstreamMs = time.Since(start).Milliseconds()

	if callErr != nil {
		// 资金安全铁律：任何网络超时、连接中断或上下文取消均视为状态不明（UNKNOWN）
		return &JSONResult{
			IsUncertain: true,
			Transport:   meta,
		}, callErr
	}
	defer resp.Body.Close()

	rawResp, readErr := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBodyBytes+1))
	meta.HTTPStatus = resp.StatusCode
	if readErr != nil {
		return &JSONResult{
			HTTPStatus:  resp.StatusCode,
			Headers:     resp.Header.Clone(),
			IsUncertain: true,
			Transport:   meta,
		}, readErr
	}
	if int64(len(rawResp)) > MaxResponseBodyBytes {
		meta.MaskedResponse = TruncateForLog(MaskJSONBytes(rawResp[:MaxResponseBodyBytes]), DefaultLogPayloadLimit)
		return &JSONResult{
			HTTPStatus:  resp.StatusCode,
			Headers:     resp.Header.Clone(),
			RawBody:     rawResp[:MaxResponseBodyBytes],
			IsUncertain: true,
			Transport:   meta,
		}, fmt.Errorf("adapter: upstream response exceeds %d bytes limit", MaxResponseBodyBytes)
	}

	meta.MaskedResponse = TruncateForLog(MaskJSONBytes(rawResp), DefaultLogPayloadLimit)
	// HTTP 5xx 及 429 限流属于上游通道不确定态，不可判定为业务终态失败
	uncertain := resp.StatusCode >= http.StatusInternalServerError || resp.StatusCode == http.StatusTooManyRequests
	return &JSONResult{
		HTTPStatus:  resp.StatusCode,
		Headers:     resp.Header.Clone(),
		RawBody:     rawResp,
		IsUncertain: uncertain,
		Transport:   meta,
	}, nil
}

// VerifyWebhookIP 校验回调来源 IP 是否命中白名单（支持逗号分隔的单 IP 与 IPv4/IPv6 CIDR 网段）。
// 若白名单为空字符串则默认放行（适配沙盒或未启用 IP 限制的通道）；支持自动剥离 sourceIP 中的端口号。
func VerifyWebhookIP(sourceIP, whitelistCSV string) bool {
	wl := strings.TrimSpace(whitelistCSV)
	if wl == "" {
		return true
	}
	ipStr := strings.TrimSpace(sourceIP)
	if ipStr == "" {
		return false
	}
	// 若来源 IP 含端口（如 1.2.3.4:54321 或 [::1]:8080），先剥离端口
	if host, _, err := net.SplitHostPort(ipStr); err == nil {
		ipStr = host
	}
	addr, err := netip.ParseAddr(ipStr)
	if err != nil {
		return false
	}
	addr = addr.Unmap()

	for _, item := range strings.Split(wl, ",") {
		entry := strings.TrimSpace(item)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			prefix, pErr := netip.ParsePrefix(entry)
			if pErr == nil && prefix.Contains(addr) {
				return true
			}
			continue
		}
		allowed, aErr := netip.ParseAddr(entry)
		if aErr == nil && allowed.Unmap() == addr {
			return true
		}
	}
	return false
}

// DecodeJSONMap 使用 json.Number 精度安全地将回调或响应报文解码为通用 map，
// 避免强类型 struct 丢失上游新增扩展字段或将大整数/金额转成 float64 导致验签失败。
func DecodeJSONMap(raw []byte) (map[string]any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, errors.New("adapter: empty json payload")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out map[string]any
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("adapter: decode json map: %w", err)
	}
	if out == nil {
		return nil, errors.New("adapter: json payload is not an object")
	}
	return out, nil
}

// MaskHeaders 对 HTTP 请求头中的敏感字段（如 Authorization / Cookie / X-API-Key）执行脱敏并输出 JSON。
func MaskHeaders(h http.Header) string {
	if len(h) == 0 {
		return "{}"
	}
	m := make(map[string]any, len(h))
	for k, vals := range h {
		if len(vals) == 1 {
			m[k] = vals[0]
		} else {
			m[k] = strings.Join(vals, ", ")
		}
	}
	sanitized := mask.SanitizeMap(m)
	b, err := json.Marshal(sanitized)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// MaskJSONBytes 对任意 JSON 报文递归脱敏敏感键并对超大字段（如回执 Base64）执行摘要截断；
// 若输入非合法 JSON，则做长度保护后返回原文。
func MaskJSONBytes(raw []byte) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ""
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err == nil && obj != nil {
		sanitized := mask.SanitizeMap(obj)
		truncateLargeStrings(sanitized, 512)
		if b, mErr := json.Marshal(sanitized); mErr == nil {
			return TruncateForLog(string(b), DefaultLogPayloadLimit)
		}
	}
	return TruncateForLog(string(trimmed), DefaultLogPayloadLimit)
}

// TruncateForLog 对过长日志文本执行截断并附加原始字节长度提示。
func TruncateForLog(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	return fmt.Sprintf("%s...[TRUNCATED total=%d bytes]", s[:maxLen], len(s))
}

// truncateLargeStrings 递归压缩 map 中超长字符串（例如回执图片 Base64），防止审计日志膨胀。
func truncateLargeStrings(m map[string]any, maxFieldLen int) {
	for k, v := range m {
		switch tv := v.(type) {
		case string:
			if len(tv) > maxFieldLen {
				m[k] = fmt.Sprintf("%s...[TRUNCATED len=%d]", tv[:64], len(tv))
			}
		case map[string]any:
			truncateLargeStrings(tv, maxFieldLen)
		case []any:
			for i, item := range tv {
				if sub, ok := item.(map[string]any); ok {
					truncateLargeStrings(sub, maxFieldLen)
				} else if s, ok := item.(string); ok && len(s) > maxFieldLen {
					tv[i] = fmt.Sprintf("%s...[TRUNCATED len=%d]", s[:64], len(s))
				}
			}
		}
	}
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
