// Package trace 提供全链路 TraceID 的提取、生成、上下文透传及 HTTP 中间件。
package trace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
)

const (
	// HeaderTraceID 平台统一全链路追踪请求头。
	HeaderTraceID = "X-Trace-Id"
	// HeaderTraceParent W3C Trace Context 标准追踪头。
	HeaderTraceParent = "traceparent"
)

type ctxKey struct{}

// WithTraceID 将 traceID 写入上下文并返回子上下文。
func WithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, ctxKey{}, strings.TrimSpace(traceID))
}

// FromContext 从上下文中读取 traceID，不存在时返回空串。
func FromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(ctxKey{}).(string)
	return v
}

// NewTraceID 生成 32 位小写十六进制随机 TraceID（兼容 W3C 128-bit 规范）。
func NewTraceID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "00000000000000000000000000000000"
	}
	return hex.EncodeToString(b[:])
}

// ExtractOrGenerate 优先从请求头 X-Trace-Id 或 traceparent 提取 TraceID，缺失时自动生成新 ID。
func ExtractOrGenerate(r *http.Request) string {
	if r != nil {
		if id := strings.TrimSpace(r.Header.Get(HeaderTraceID)); id != "" {
			return id
		}
		if tp := strings.TrimSpace(r.Header.Get(HeaderTraceParent)); tp != "" {
			parts := strings.Split(tp, "-")
			if len(parts) >= 2 && len(parts[1]) == 32 {
				return parts[1]
			}
		}
	}
	return NewTraceID()
}

// Middleware 确保每个 HTTP 请求均携带 TraceID，同时写入响应头与请求上下文。
func Middleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		traceID := ExtractOrGenerate(r)
		w.Header().Set(HeaderTraceID, traceID)
		next(w, r.WithContext(WithTraceID(r.Context(), traceID)))
	}
}
