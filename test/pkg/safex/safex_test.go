package safex_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charliswen/trade_go/pkg/safex"
)

// TestSafeGoRecoversPanic 验证 safex.GoWithHandler 可安全拦截后台协程 Panic 并回调告警处理器而不崩溃进程。
func TestSafeGoRecoversPanic(t *testing.T) {
	done := make(chan any, 1)
	safex.GoWithHandler(context.Background(), "panic-worker", func(context.Context) {
		panic("unexpected nil deref")
	}, func(r any, stack []byte) {
		if len(stack) == 0 {
			t.Error("expected non-empty stack trace")
		}
		done <- r
	})

	select {
	case got := <-done:
		if got != "unexpected nil deref" {
			t.Fatalf("unexpected panic value: %v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for panic recovery")
	}
}

// TestRetryExponentialBackoffAndPermanent 验证指数退避重试在临时错误后成功收敛，并在遇到 Permanent 错误时立刻中止。
func TestRetryExponentialBackoffAndPermanent(t *testing.T) {
	ctx := context.Background()

	// 1. 前 2 次失败，第 3 次成功
	var attempts atomic.Int32
	err := safex.Retry(ctx, safex.RetryOptions{
		MaxAttempts: 4,
		BaseDelay:   5 * time.Millisecond,
		MaxDelay:    20 * time.Millisecond,
	}, func(_ context.Context, attempt int) error {
		attempts.Store(int32(attempt))
		if attempt < 3 {
			return errors.New("temporary network glitch")
		}
		return nil
	})
	if err != nil || attempts.Load() != 3 {
		t.Fatalf("expected success on attempt 3, got attempts=%d err=%v", attempts.Load(), err)
	}

	// 2. Permanent 不可重试错误在第 1 次即刻中止
	sentinel := errors.New("400 bad request")
	attempts.Store(0)
	err = safex.Retry(ctx, safex.RetryOptions{
		MaxAttempts: 5,
		BaseDelay:   5 * time.Millisecond,
	}, func(_ context.Context, attempt int) error {
		attempts.Store(int32(attempt))
		return safex.Permanent(sentinel)
	})
	if !errors.Is(err, sentinel) || attempts.Load() != 1 {
		t.Fatalf("expected Permanent error to stop at attempt 1, got attempts=%d err=%v", attempts.Load(), err)
	}
}
