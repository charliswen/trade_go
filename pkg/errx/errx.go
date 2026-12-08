// Package errx 定义全仓统一的业务与协议错误码，以及面向前端/商户的标准 JSON 错误响应写入器。
package errx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"trade_go/pkg/trace"
)

// 与 platform_admin 统一入口网关及商户 OpenAPI 对齐的标准错误码。
const (
	CodeOK               = "OK"                   // 成功
	CodeBadRequest       = "BAD_REQUEST"          // 参数错误
	CodeUnauthenticated  = "UNAUTHENTICATED"      // 未认证或签名失效
	CodeForbidden        = "FORBIDDEN"            // 无权限或 IP 白名单拒绝
	CodeNotFound         = "NOT_FOUND"            // 资源不存在
	CodeConflict         = "CONFLICT"             // 业务冲突或并发更新失败
	CodeRateLimited      = "RATE_LIMITED"         // 触发频次限流
	CodeInsufficientFund = "INSUFFICIENT_BALANCE" // 商户可用余额不足
	CodeChannelTimeout   = "CHANNEL_TIMEOUT"      // 上游通道超时（严禁直接判定代付失败）
	CodeInternalError    = "INTERNAL_ERROR"       // 内部系统异常
)

// Error 表示携带 HTTP 状态码、机器可读错误码与底层原因的结构化错误。
type Error struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"-"`
	Cause      error  `json:"-"`
}

func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s (%v)", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error {
	return e.Cause
}

// New 创建不带底层 cause 的标准业务错误。
func New(httpStatus int, code, message string) *Error {
	return &Error{HTTPStatus: httpStatus, Code: code, Message: message}
}

// Wrap 包装底层错误并绑定业务错误码，避免对外暴露内部堆栈细节。
func Wrap(httpStatus int, code, message string, cause error) *Error {
	return &Error{HTTPStatus: httpStatus, Code: code, Message: message, Cause: cause}
}

func BadRequest(msg string) *Error { return New(http.StatusBadRequest, CodeBadRequest, msg) }
func Unauthenticated(msg string) *Error {
	return New(http.StatusUnauthorized, CodeUnauthenticated, msg)
}
func Forbidden(msg string) *Error { return New(http.StatusForbidden, CodeForbidden, msg) }
func NotFound(msg string) *Error  { return New(http.StatusNotFound, CodeNotFound, msg) }
func Conflict(msg string) *Error    { return New(http.StatusConflict, CodeConflict, msg) }
func RateLimited(msg string) *Error { return New(http.StatusTooManyRequests, CodeRateLimited, msg) }
func Internal(msg string, err error) *Error {
	return Wrap(http.StatusInternalServerError, CodeInternalError, msg, err)
}

// ResponseBody 与 platform_admin 前端全局拦截器对齐的标准错误响应体。
type ResponseBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	TraceID string `json:"trace_id"`
}

// WriteError 将任意 error 转换为统一 JSON 错误响应输出，并自动附带 TraceID。
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	code := CodeInternalError
	msg := "internal server error"

	var appErr *Error
	if errors.As(err, &appErr) {
		if appErr.HTTPStatus > 0 {
			status = appErr.HTTPStatus
		}
		if appErr.Code != "" {
			code = appErr.Code
		}
		if appErr.Message != "" {
			msg = appErr.Message
		}
	}

	traceID := ""
	if r != nil {
		traceID = trace.FromContext(r.Context())
		if traceID == "" {
			traceID = trace.ExtractOrGenerate(r)
		}
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if traceID != "" {
		w.Header().Set(trace.HeaderTraceID, traceID)
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(ResponseBody{
		Code:    code,
		Message: msg,
		TraceID: traceID,
	})
}
