package hotcache_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charliswen/trade_go/pkg/hotcache"
)

type fakeL2Store struct {
	mu   sync.RWMutex
	data map[string]string
	gets atomic.Int64
	sets atomic.Int64
	dels atomic.Int64
}

func newFakeL2Store() *fakeL2Store {
	return &fakeL2Store{data: make(map[string]string)}
}

func (f *fakeL2Store) Get(_ context.Context, key string) (string, bool, error) {
	f.gets.Add(1)
	f.mu.RLock()
	v, ok := f.data[key]
	f.mu.RUnlock()
	return v, ok, nil
}

func (f *fakeL2Store) Set(_ context.Context, key string, val string, _ time.Duration) error {
	f.sets.Add(1)
	f.mu.Lock()
	f.data[key] = val
	f.mu.Unlock()
	return nil
}

func (f *fakeL2Store) Del(_ context.Context, keys ...string) error {
	f.dels.Add(1)
	f.mu.Lock()
	for _, k := range keys {
		delete(f.data, k)
	}
	f.mu.Unlock()
	return nil
}

// TestHotCacheL1L2SingleFlightAndTTL 验证二级缓存的 SingleFlight 防并发击穿、L1 TTL 过期回落 L2 以及双删一致性。
func TestHotCacheL1L2SingleFlightAndTTL(t *testing.T) {
	ctx := context.Background()
	l2 := newFakeL2Store()

	now := time.Now()
	var nowMu sync.RWMutex
	nowFn := func() time.Time {
		nowMu.RLock()
		defer nowMu.RUnlock()
		return now
	}

	c := hotcache.New[string](hotcache.Options{
		L1TTL:    10 * time.Second,
		L2TTL:    5 * time.Minute,
		L2Prefix: "test:cost:",
		L2:       l2,
		NowFunc:  nowFn,
	})

	// 1. 50 协程并发回源同一热点键 -> SingleFlight 保证只回源 DB 1 次
	var originCalls atomic.Int64
	const workers = 50
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			val, err := c.GetOrLoad(ctx, "haipay:1", func(context.Context) (string, error) {
				originCalls.Add(1)
				time.Sleep(15 * time.Millisecond)
				return "rate=0.025", nil
			})
			if err != nil || val != "rate=0.025" {
				t.Errorf("unexpected result: val=%q err=%v", val, err)
			}
		}()
	}
	wg.Wait()
	if originCalls.Load() != 1 {
		t.Fatalf("expected SingleFlight to deduplicate to 1 origin call, got %d", originCalls.Load())
	}

	// 2. 推进虚拟时钟使 L1 过期 -> 应命中 L2 Redis 而不再打源库
	nowMu.Lock()
	now = now.Add(15 * time.Second)
	nowMu.Unlock()

	val, err := c.GetOrLoad(ctx, "haipay:1", func(context.Context) (string, error) {
		originCalls.Add(1)
		return "rate=0.999", nil
	})
	if err != nil || val != "rate=0.025" || originCalls.Load() != 1 {
		t.Fatalf("expected L2 hit after L1 expiry, got val=%q originCalls=%d err=%v", val, originCalls.Load(), err)
	}

	// 3. Delete 同步淘汰 L1 与 L2 -> 下次读取重新回源加载最新值
	if err := c.Delete(ctx, "haipay:1"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	val2, err := c.GetOrLoad(ctx, "haipay:1", func(context.Context) (string, error) {
		originCalls.Add(1)
		return "rate=0.018", nil
	})
	if err != nil || val2 != "rate=0.018" || originCalls.Load() != 2 {
		t.Fatalf("expected reload after Delete, got val=%q originCalls=%d err=%v", val2, originCalls.Load(), err)
	}
}

// TestHotCacheMultiReplicaHotReload 模拟两个独立服务副本共享广播总线，验证单副本写后广播可毫秒级热更新其他副本 L1 缓存，
// 且按 Scope 精准隔离不误清无关缓存。
func TestHotCacheMultiReplicaHotReload(t *testing.T) {
	ctx := context.Background()
	bus := hotcache.NewMemoryBroadcaster()

	// 副本 A 与副本 B 各自拥有独立的 L1 缓存实例
	costA := hotcache.New[string](hotcache.Options{L1TTL: 5 * time.Minute})
	costB := hotcache.New[string](hotcache.Options{L1TTL: 5 * time.Minute})
	acctB := hotcache.New[string](hotcache.Options{L1TTL: 5 * time.Minute})

	mgrA := hotcache.NewManager(bus)
	mgrA.Register("cost_rule", costA)
	mgrA.Start(ctx)
	defer mgrA.Stop()

	mgrB := hotcache.NewManager(bus)
	mgrB.Register("cost_rule", costB)
	mgrB.Register("account", acctB)
	mgrB.Start(ctx)
	defer mgrB.Stop()

	// 等待订阅者注册就绪
	time.Sleep(15 * time.Millisecond)

	// 预热副本 A 与副本 B 的 L1 缓存
	_, _ = costA.GetOrLoad(ctx, "haipay:1", func(context.Context) (string, error) { return "old_rate", nil })
	_, _ = costB.GetOrLoad(ctx, "haipay:1", func(context.Context) (string, error) { return "old_rate", nil })
	_, _ = acctB.GetOrLoad(ctx, "acc_01", func(context.Context) (string, error) { return "acc_v1", nil })

	// 副本 A 广播淘汰 cost_rule 域下的 haipay:1
	if err := mgrA.NotifyChange(ctx, "cost_rule", "haipay:1", "admin_rate_update"); err != nil {
		t.Fatalf("NotifyChange failed: %v", err)
	}

	// 轮询短等待副本 B 收到异步广播并完成热更淘汰
	deadline := time.Now().Add(500 * time.Millisecond)
	reloaded := false
	for time.Now().Before(deadline) {
		v, _ := costB.GetOrLoad(ctx, "haipay:1", func(context.Context) (string, error) { return "new_rate", nil })
		if v == "new_rate" {
			reloaded = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !reloaded {
		t.Fatal("expected replica B cost_rule L1 cache to be invalidated and reloaded via broadcast")
	}

	// 校验 Scope 隔离：副本 B 的 account 域缓存未受 cost_rule 广播影响
	accVal, _ := acctB.GetOrLoad(ctx, "acc_01", func(context.Context) (string, error) { return "should_not_reload", nil })
	if accVal != "acc_v1" {
		t.Fatalf("expected account scope untouched, got %q", accVal)
	}

	// 广播 ScopeAll -> 清空副本 B 全部域缓存
	_ = mgrA.NotifyChange(ctx, hotcache.ScopeAll, "", "global_refresh")
	deadline = time.Now().Add(500 * time.Millisecond)
	accReloaded := false
	for time.Now().Before(deadline) {
		v, _ := acctB.GetOrLoad(ctx, "acc_01", func(context.Context) (string, error) { return "acc_v2", nil })
		if v == "acc_v2" {
			accReloaded = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !accReloaded {
		t.Fatal("expected ScopeAll broadcast to invalidate account cache on replica B")
	}
}
