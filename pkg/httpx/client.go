// Package httpx 提供全仓复用的安全出站 HTTP 客户端工具，统一支持 JSON、Form 表单与二进制文件流（PDF/ZIP/对账单）下载，
// 内置出口代理（http/https/socks5）、连接池与超时控制、响应体上限保护、耗时采集、请求/响应自动脱敏与不确定态（5xx/429/超时）判定。
package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"trade_go/pkg/mask"
)

const (
	// DefaultTimeout 为通用出站 HTTP 请求默认超时时间（15 秒）。
	DefaultTimeout = 15 * time.Second
	// DefaultMaxBodyBytes 为常规 JSON/Form 接口响应体上限（2MB），防止异常大报文撑爆内存。
	DefaultMaxBodyBytes int64 = 2 << 20
	// DefaultMaxDownloadBytes 为二进制回执单（PDF/ZIP）与对账单下载响应体上限（20MB）。
	DefaultMaxDownloadBytes int64 = 20 << 20
	// DefaultLogPayloadLimit 限制审计日志脱敏报文单段最大长度（16KB）。
	DefaultLogPayloadLimit = 16384
)

// NewClient 构造统一配置连接池、强制超时与可选出口代理的 *http.Client。
// proxyURL 支持 http://、https://、socks5://、socks5h://；为空时直连。
func NewClient(timeout time.Duration, proxyURL string) (*http.Client, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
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

	raw := strings.TrimSpace(proxyURL)
	if raw != "" {
		u, err := url.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("httpx: invalid proxy url %q: %w", raw, err)
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https", "socks5", "socks5h":
			tr.Proxy = http.ProxyURL(u)
		default:
			return nil, fmt.Errorf("httpx: unsupported proxy scheme %q", u.Scheme)
		}
	}

	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}, nil
}

// Request 描述一次标准化出站 HTTP 请求。
type Request struct {
	Method       string            // HTTP 方法（默认 POST，Body 为空时可为 GET）
	URL          string            // 目标完整 URL
	Endpoint     string            // 审计日志使用的逻辑端点（为空时默认提取 URL.Path）
	Headers      map[string]string // 自定义请求头
	Query        url.Values        // 可选 URL Query 参数（会追加到 URL 后）
	Body         []byte            // 已编码的原始请求体字节
	ContentType  string            // 请求 Content-Type（非空时设置）
	Accept       string            // 请求 Accept 头（默认 application/json）
	MaxBodyBytes int64             // 响应体最大允许字节数（<=0 时采用 DefaultMaxBodyBytes）
	BinaryResp   bool              // 预期返回二进制文件流（为 true 时响应审计日志仅记录字节大小摘要）
}

// Response 封装一次标准化出站 HTTP 响应结果与自动脱敏审计信息。
type Response struct {
	StatusCode     int         // HTTP 状态码（网络层失败时为 0）
	Headers        http.Header // 原始响应头
	Body           []byte      // 原始响应体字节
	ContentType    string      // 响应 Content-Type
	FileName       string      // 从 Content-Disposition 解析出的建议文件名（下载接口常用）
	DurationMs     int64       // 请求往返耗时（毫秒）
	Endpoint       string      // 逻辑端点标识
	IsUncertain    bool        // 网络错误/超时或 HTTP >= 500 / 429 时为 true（资金类场景必须按 UNKNOWN 处理）
	MaskedHeaders  string      // 已脱敏的请求头 JSON
	MaskedRequest  string      // 已脱敏的请求报文
	MaskedResponse string      // 已脱敏的响应报文或二进制摘要
}

// Do 执行通用出站 HTTP 请求，统一处理 Query 拼接、超时耗时采集、响应体上限保护与审计脱敏。
func Do(ctx context.Context, client *http.Client, spec Request) (*Response, error) {
	if client == nil {
		var err error
		client, err = NewClient(DefaultTimeout, "")
		if err != nil {
			return nil, err
		}
	}
	targetURL := strings.TrimSpace(spec.URL)
	if targetURL == "" {
		return nil, errors.New("httpx: empty request url")
	}
	if len(spec.Query) > 0 {
		u, err := url.Parse(targetURL)
		if err != nil {
			return nil, fmt.Errorf("httpx: parse url: %w", err)
		}
		q := u.Query()
		for k, vals := range spec.Query {
			for _, v := range vals {
				q.Add(k, v)
			}
		}
		u.RawQuery = q.Encode()
		targetURL = u.String()
	}

	method := strings.ToUpper(strings.TrimSpace(spec.Method))
	if method == "" {
		if len(spec.Body) > 0 {
			method = http.MethodPost
		} else {
			method = http.MethodGet
		}
	}

	var reader io.Reader
	if len(spec.Body) > 0 {
		reader = bytes.NewReader(spec.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, targetURL, reader)
	if err != nil {
		return nil, fmt.Errorf("httpx: build request: %w", err)
	}
	if spec.ContentType != "" {
		httpReq.Header.Set("Content-Type", spec.ContentType)
	}
	accept := spec.Accept
	if accept == "" && !spec.BinaryResp {
		accept = "application/json"
	}
	if accept != "" {
		httpReq.Header.Set("Accept", accept)
	}
	for k, v := range spec.Headers {
		httpReq.Header.Set(k, v)
	}

	endpoint := strings.TrimSpace(spec.Endpoint)
	if endpoint == "" {
		if u, uErr := url.Parse(targetURL); uErr == nil {
			endpoint = u.Path
		} else {
			endpoint = targetURL
		}
	}

	maxBytes := spec.MaxBodyBytes
	if maxBytes <= 0 {
		if spec.BinaryResp {
			maxBytes = DefaultMaxDownloadBytes
		} else {
			maxBytes = DefaultMaxBodyBytes
		}
	}

	out := &Response{
		Endpoint:      endpoint,
		MaskedHeaders: MaskHeaders(httpReq.Header),
		MaskedRequest: MaskPayload(spec.ContentType, spec.Body),
	}

	start := time.Now()
	resp, callErr := client.Do(httpReq)
	out.DurationMs = time.Since(start).Milliseconds()

	if callErr != nil {
		out.IsUncertain = true
		return out, callErr
	}
	defer resp.Body.Close()

	out.StatusCode = resp.StatusCode
	out.Headers = resp.Header.Clone()
	out.ContentType = resp.Header.Get("Content-Type")
	out.FileName = ParseContentDispositionFilename(resp.Header.Get("Content-Disposition"))

	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if readErr != nil {
		out.IsUncertain = true
		return out, readErr
	}
	if int64(len(raw)) > maxBytes {
		out.Body = raw[:maxBytes]
		out.IsUncertain = true
		out.MaskedResponse = formatRespForLog(spec.BinaryResp, out.ContentType, out.Body)
		return out, fmt.Errorf("httpx: response body exceeds %d bytes limit", maxBytes)
	}

	out.Body = raw
	out.MaskedResponse = formatRespForLog(spec.BinaryResp, out.ContentType, out.Body)
	out.IsUncertain = resp.StatusCode >= http.StatusInternalServerError || resp.StatusCode == http.StatusTooManyRequests
	return out, nil
}

// DoJSON 发送 JSON 请求（自动序列化结构体/Map，默认 POST），返回含脱敏审计信息的 Response。
func DoJSON(ctx context.Context, client *http.Client, method, targetURL string, headers map[string]string, body any) (*Response, error) {
	var raw []byte
	switch b := body.(type) {
	case nil:
	case []byte:
		raw = b
	case string:
		raw = []byte(b)
	default:
		var err error
		raw, err = json.Marshal(b)
		if err != nil {
			return nil, fmt.Errorf("httpx: marshal json body: %w", err)
		}
	}
	if strings.TrimSpace(method) == "" {
		method = http.MethodPost
	}
	ct := ""
	if len(raw) > 0 {
		ct = "application/json; charset=utf-8"
	}
	return Do(ctx, client, Request{
		Method:      method,
		URL:         targetURL,
		Headers:     headers,
		Body:        raw,
		ContentType: ct,
		Accept:      "application/json",
	})
}

// DoForm 发送 application/x-www-form-urlencoded 表单请求（兼容东南亚本地 PSP 及传统表单接口）。
func DoForm(ctx context.Context, client *http.Client, method, targetURL string, headers map[string]string, form url.Values) (*Response, error) {
	if strings.TrimSpace(method) == "" {
		method = http.MethodPost
	}
	encoded := []byte(form.Encode())
	return Do(ctx, client, Request{
		Method:      method,
		URL:         targetURL,
		Headers:     headers,
		Body:        encoded,
		ContentType: "application/x-www-form-urlencoded; charset=utf-8",
		Accept:      "*/*",
	})
}

// DownloadBinary 下载二进制文件流（如代付 PDF/ZIP 电子回执或 T+1 对账单），默认上限 20MB，
// 自动从 Content-Disposition 解析文件名，并避免将二进制乱码写入脱敏日志。
func DownloadBinary(ctx context.Context, client *http.Client, method, targetURL string, headers map[string]string, jsonBody any) (*Response, error) {
	var (
		raw []byte
		ct  string
	)
	if jsonBody != nil {
		switch b := jsonBody.(type) {
		case []byte:
			raw = b
		case string:
			raw = []byte(b)
		default:
			var err error
			raw, err = json.Marshal(b)
			if err != nil {
				return nil, fmt.Errorf("httpx: marshal download request body: %w", err)
			}
		}
		ct = "application/json; charset=utf-8"
	}
	return Do(ctx, client, Request{
		Method:       method,
		URL:          targetURL,
		Headers:      headers,
		Body:         raw,
		ContentType:  ct,
		Accept:       "*/*",
		MaxBodyBytes: DefaultMaxDownloadBytes,
		BinaryResp:   true,
	})
}

// DecodeJSONMap 使用 json.Number 精度安全地将 JSON 字节解码为通用 map，
// 防止强类型 struct 丢失上游新增字段或将大整数/金额转成 float64。
func DecodeJSONMap(raw []byte) (map[string]any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, errors.New("httpx: empty json payload")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out map[string]any
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("httpx: decode json map: %w", err)
	}
	if out == nil {
		return nil, errors.New("httpx: json payload is not an object")
	}
	return out, nil
}

// MaskHeaders 对 HTTP 请求头中的敏感键（含连字符格式如 X-Api-Key / Authorization）执行脱敏并编码为 JSON。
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
	b, err := json.Marshal(mask.SanitizeMap(m))
	if err != nil {
		return "{}"
	}
	return string(b)
}

// MaskPayload 按 Content-Type 对 JSON 或 URL Form 报文执行敏感字段脱敏与超长字段截断。
func MaskPayload(contentType string, raw []byte) string {
	if len(bytes.TrimSpace(raw)) == 0 {
		return ""
	}
	if strings.Contains(strings.ToLower(contentType), "application/x-www-form-urlencoded") {
		if vals, err := url.ParseQuery(string(raw)); err == nil {
			m := make(map[string]any, len(vals))
			for k, v := range vals {
				if len(v) == 1 {
					m[k] = v[0]
				} else {
					m[k] = strings.Join(v, ",")
				}
			}
			sanitized := mask.SanitizeMap(m)
			truncateLargeStrings(sanitized, 512)
			if b, mErr := json.Marshal(sanitized); mErr == nil {
				return TruncateForLog(string(b), DefaultLogPayloadLimit)
			}
		}
	}
	return MaskJSONBytes(raw)
}

// MaskJSONBytes 对 JSON 报文（对象或数组）递归脱敏敏感键与纯文本 Luhn PAN，并压缩超长字段（如回执 Base64）；
// 非 JSON 原始文本同样执行 Luhn PAN 扫描脱敏后再做长度截断保护。
func MaskJSONBytes(raw []byte) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ""
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var anyVal any
	if err := dec.Decode(&anyVal); err == nil && anyVal != nil {
		switch typed := anyVal.(type) {
		case map[string]any:
			sanitized := mask.SanitizeMap(typed)
			truncateLargeStrings(sanitized, 512)
			if b, mErr := json.Marshal(sanitized); mErr == nil {
				return TruncateForLog(string(b), DefaultLogPayloadLimit)
			}
		case []any:
			sanitized := mask.SanitizeSlice(typed)
			if b, mErr := json.Marshal(sanitized); mErr == nil {
				return TruncateForLog(string(b), DefaultLogPayloadLimit)
			}
		}
	}
	return TruncateForLog(mask.SanitizeTextPAN(string(trimmed)), DefaultLogPayloadLimit)
}

// TruncateForLog 对超过 maxLen 字节的日志文本执行截断并附带原始字节长度。
func TruncateForLog(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	return fmt.Sprintf("%s...[TRUNCATED total=%d bytes]", s[:maxLen], len(s))
}

// ParseContentDispositionFilename 从 HTTP Content-Disposition 响应头解析下载文件名，
// 兼容标准 filename="..." 与 RFC 5987 的 filename*=UTF-8”... 写法（如 HaiPay PDF/ZIP 凭证接口）。
func ParseContentDispositionFilename(cd string) string {
	trimmed := strings.TrimSpace(cd)
	if trimmed == "" {
		return ""
	}
	if _, params, err := mime.ParseMediaType(trimmed); err == nil {
		if name := strings.TrimSpace(params["filename"]); name != "" {
			return name
		}
	}
	for _, part := range strings.Split(trimmed, ";") {
		p := strings.TrimSpace(part)
		lower := strings.ToLower(p)
		if strings.HasPrefix(lower, "filename*=") {
			val := strings.TrimSpace(p[len("filename*="):])
			if idx := strings.Index(val, "''"); idx >= 0 {
				val = val[idx+2:]
			}
			if unescaped, err := url.QueryUnescape(strings.Trim(val, `"`)); err == nil && unescaped != "" {
				return unescaped
			}
			return strings.Trim(val, `"`)
		}
		if strings.HasPrefix(lower, "filename=") {
			return strings.Trim(strings.TrimSpace(p[len("filename="):]), `"`)
		}
	}
	return ""
}

func formatRespForLog(binaryResp bool, contentType string, body []byte) string {
	if binaryResp && !strings.Contains(strings.ToLower(contentType), "application/json") {
		return fmt.Sprintf("[BINARY content_type=%q bytes=%d]", contentType, len(body))
	}
	return TruncateForLog(MaskJSONBytes(body), DefaultLogPayloadLimit)
}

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
