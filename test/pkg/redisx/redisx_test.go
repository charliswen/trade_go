package redisx_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/charliswen/trade_go/pkg/redisx"
)

// TestRedisXDistributedLockSafeUnlockAndRenew 验证分布式互斥锁的抢占互斥、过期后防止旧持锁人误删新锁、
// 原子续租与 WithLock 自动释放。
func TestRedisXDistributedLockSafeUnlockAndRenew(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	var mu sync.RWMutex
	nowFn := func() time.Time {
		mu.RLock()
		defer mu.RUnlock()
		return now
	}

	cli := redisx.NewWithBackend(redisx.NewMemoryBackend(nowFn), nowFn)

	// 1. A 成功加锁，B 抢占失败
	lockA, err := cli.Lock(ctx, "lock:payout:PO001", 10*time.Second)
	if err != nil {
		t.Fatalf("Lock A failed: %v", err)
	}
	if _, err := cli.Lock(ctx, "lock:payout:PO001", 10*time.Second); !errors.Is(err, redisx.ErrLockNotAcquired) {
		t.Fatalf("expected ErrLockNotAcquired for B, got %v", err)
	}

	// 2. 模拟 A 锁过期后被 B 接管，A 延迟执行 Unlock 绝不可误删 B 的锁
	mu.Lock()
	now = now.Add(15 * time.Second)
	mu.Unlock()

	lockB, err := cli.Lock(ctx, "lock:payout:PO001", 10*time.Second)
	if err != nil {
		t.Fatalf("Lock B after expiry failed: %v", err)
	}
	if err := lockA.Unlock(ctx); err != nil {
		t.Fatalf("stale Lock A Unlock err: %v", err)
	}
	// 验证 B 仍持有锁（续租应成功，且 C 无法抢占）
	renewed, err := lockB.Renew(ctx, 20*time.Second)
	if err != nil || !renewed {
		t.Fatalf("expected Lock B renew to succeed (not deleted by stale A), renewed=%v err=%v", renewed, err)
	}
	if _, err := cli.Lock(ctx, "lock:payout:PO001", 10*time.Second); !errors.Is(err, redisx.ErrLockNotAcquired) {
		t.Fatalf("expected lock still held by B, got %v", err)
	}
	_ = lockB.Unlock(ctx)

	// 3. WithLock 执行完成后自动释放锁
	called := false
	if err := cli.WithLock(ctx, "lock:job:sync", 5*time.Second, func(context.Context) error {
		called = true
		return nil
	}); err != nil || !called {
		t.Fatalf("WithLock failed: called=%v err=%v", called, err)
	}
	if lockC, err := cli.Lock(ctx, "lock:job:sync", 5*time.Second); err != nil {
		t.Fatalf("expected lock released after WithLock, got %v", err)
	} else {
		_ = lockC.Unlock(ctx)
	}
}

// TestRedisXJSONKVIdempotencyAndSlidingWindow 验证泛型 JSON 读写、幂等防重去重键及滑动窗口限流器的窗口滑出行为。
func TestRedisXJSONKVIdempotencyAndSlidingWindow(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	var mu sync.RWMutex
	nowFn := func() time.Time {
		mu.RLock()
		defer mu.RUnlock()
		return now
	}
	cli := redisx.NewWithBackend(redisx.NewMemoryBackend(nowFn), nowFn)

	// 1. 泛型 JSON 读写
	type sampleCfg struct {
		Code string `json:"code"`
		Rate string `json:"rate"`
	}
	if err := redisx.SetJSON(ctx, cli, "cfg:test", sampleCfg{Code: "HAIPAY", Rate: "0.025"}, time.Minute); err != nil {
		t.Fatalf("SetJSON failed: %v", err)
	}
	got, ok, err := redisx.GetJSON[sampleCfg](ctx, cli, "cfg:test")
	if err != nil || !ok || got.Code != "HAIPAY" || got.Rate != "0.025" {
		t.Fatalf("GetJSON failed: got=%+v ok=%v err=%v", got, ok, err)
	}

	// 2. 幂等防重键 TryAcquireOnce
	first, err := cli.TryAcquireOnce(ctx, "dedup:cb:001", time.Minute)
	second, err2 := cli.TryAcquireOnce(ctx, "dedup:cb:001", time.Minute)
	if err != nil || err2 != nil || !first || second {
		t.Fatalf("TryAcquireOnce unexpected: first=%v second=%v err=%v/%v", first, second, err, err2)
	}

	// 3. 滑动窗口限流：10s 内最多 3 次；第 4 次拒绝；滑出 10s 后重新放行
	for i := int64(1); i <= 3; i++ {
		allowed, count, err := cli.AllowSlidingWindow(ctx, "rl:merchant:1001", 3, 10*time.Second)
		if err != nil || !allowed || count != i {
			t.Fatalf("req #%d expected allowed count=%d, got allowed=%v count=%d err=%v", i, i, allowed, count, err)
		}
	}
	allowed4, count4, err := cli.AllowSlidingWindow(ctx, "rl:merchant:1001", 3, 10*time.Second)
	if err != nil || allowed4 || count4 != 3 {
		t.Fatalf("req #4 expected rejected with count=3, got allowed=%v count=%d err=%v", allowed4, count4, err)
	}

	mu.Lock()
	now = now.Add(11 * time.Second)
	mu.Unlock()

	allowed5, count5, err := cli.AllowSlidingWindow(ctx, "rl:merchant:1001", 3, 10*time.Second)
	if err != nil || !allowed5 || count5 != 1 {
		t.Fatalf("req #5 after window slide expected allowed count=1, got allowed=%v count=%d err=%v", allowed5, count5, err)
	}
}
