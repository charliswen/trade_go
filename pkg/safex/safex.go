// Package safex 提供微服务后台异步协程的 Panic 兜底保护（防单点异常拖垮整个进程）
// 以及带指数退避与不可重试错误标记的通用重试工具。
package safex

import (
	"context"
	"errors"
	"runtime/debug"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

// Recover 用于在 defer 中捕获当前协程 Panic，输出包含任务名与完整调用栈的错误日志并可选执行回调。
func Recover(name string, onPanic func(recovered any, stack []byte)) {
	if r := recover(); r != nil {
		stack := debug.Stack()
		logx.Errorf("safex: recovered panic in %q: %v\n%s", name, r, string(stack))
		if onPanic != nil {
			onPanic(r, stack)
		}
	}
}

// Go 安全启动一个后台协程，内置 Panic 恢复兜底，避免后台任务异常导致主服务进程崩溃。
func Go(ctx context.Context, name string, fn func(context.Context)) {
	if fn == nil {
		return
	}
	go func() {
		defer Recover(name, nil)
		fn(ctx)
	}()
}

// GoWithHandler 安全启动一个后台协程，发生 Panic 时除日志留痕外还会触发自定义告警/指标回调。
func GoWithHandler(ctx context.Context, name string, fn func(context.Context), onPanic func(recovered any, stack []byte)) {
	if fn == nil {
		return
	}
	go func() {
		defer Recover(name, onPanic)
		fn(ctx)
	}()
}

type permanentError struct {
	err error
}

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

// Permanent 将错误标记为“永久性/不可重试错误”，Retry 遇到该错误将立即终止重试并解包返回原错误。
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err: err}
}

// IsPermanent 判断错误链中是否包含不可重试标记。
func IsPermanent(err error) bool {
	var pe *permanentError
	return errors.As(err, &pe)
}

// RetryOptions 配置指数退避重试参数。
type RetryOptions struct {
	MaxAttempts int           // 最大尝试次数（含首次调用，默认 3）
	BaseDelay   time.Duration // 首次重试等待间隔（默认 100ms，后续按 2^n 指数放大）
	MaxDelay    time.Duration // 单次重试等待上限（默认 5s）
}

// Retry 以指数退避策略执行 fn，直至成功、达到最大重试次数、遇到 Permanent 错误或 ctx 取消。
func Retry(ctx context.Context, opts RetryOptions, fn func(ctx context.Context, attempt int) error) error {
	if fn == nil {
		return nil
	}
	maxAttempts := opts.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	baseDelay := opts.BaseDelay
	if baseDelay <= 0 {
		baseDelay = 100 * time.Millisecond
	}
	maxDelay := opts.MaxDelay
	if maxDelay <= 0 {
		maxDelay = 5 * time.Second
	}

	var lastErr error
	delay := baseDelay
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if ctx.Err() != nil {
			if lastErr != nil {
				return lastErr
			}
			return ctx.Err()
		}

		err := fn(ctx, attempt)
		if err == nil {
			return nil
		}
		if IsPermanent(err) {
			var pe *permanentError
			errors.As(err, &pe)
			return pe.err
		}
		lastErr = err
		if attempt == maxAttempts {
			break
		}

		wait := delay
		if wait > maxDelay {
			wait = maxDelay
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		if delay < maxDelay {
			delay *= 2
			if delay > maxDelay {
				delay = maxDelay
			}
		}
	}
	return lastErr
}
