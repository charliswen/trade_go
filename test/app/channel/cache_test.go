package channel_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/adapter/impls/sandbox"
	"github.com/charliswen/trade_go/pkg/hotcache"
)

type countingLoader struct {
	inner adapter.CredentialLoader
	calls atomic.Int64
}

func (c *countingLoader) LoadAccount(ctx context.Context, code string, checkStatus bool) (*adapter.ResolvedAccount, error) {
	c.calls.Add(1)
	return c.inner.LoadAccount(ctx, code, checkStatus)
}

// TestCachedCredentialLoaderHitAndHotReload 验证 CachedCredentialLoader 的 L1 缓存命中（避免重复查库与解密）、
// 停用状态精确拦截以及热更新广播后的毫秒级即时生效。
func TestCachedCredentialLoaderHitAndHotReload(t *testing.T) {
	ctx := context.Background()
	reg := adapter.NewRegistry()
	sbx := sandbox.New()
	if err := reg.Register(sbx); err != nil {
		t.Fatalf("Register sandbox: %v", err)
	}

	static := adapter.NewStaticCredentialLoader()
	cred := newSandboxTestCred("")
	cred.ChannelCode = "HOT_SBX"
	cred.AccountCode = "HOT_SBX_MID01"
	static.Put("HOT_SBX_MID01", adapter.StaticAccountEntry{
		Enabled:     true,
		AdapterCode: sandbox.AdapterCode,
		Credentials: cred,
	})

	counter := &countingLoader{inner: static}
	cached := adapter.NewCachedCredentialLoader(counter, 5*time.Minute)

	bus := hotcache.NewMemoryBroadcaster()
	mgr := hotcache.NewManager(bus)
	mgr.Register("account", cached)
	mgr.Start(ctx)
	defer mgr.Stop()

	dispatcher := adapter.NewDispatcher(reg, cached)

	// 1. 连续发起 10 次代收与查单调用，底层 loader 仅应被命中 1 次
	for i := 0; i < 10; i++ {
		resp, err := dispatcher.CreatePayin(ctx, "HOT_SBX_MID01", adapter.PayinRequest{
			OrderNo:  "PI_HOT_001",
			Currency: "USD",
			Amount:   decimal.RequireFromString("50.00"),
		})
		if err != nil || resp.Status != adapter.StatusPending {
			t.Fatalf("CreatePayin #%d failed: resp=%+v err=%v", i, resp, err)
		}
		if _, err := dispatcher.QueryPayin(ctx, "HOT_SBX_MID01", adapter.QueryPayinRequest{OrderNo: "PI_HOT_001"}); err != nil {
			t.Fatalf("QueryPayin #%d failed: %v", i, err)
		}
	}
	if counter.calls.Load() != 1 {
		t.Fatalf("expected cached credential loader to call origin exactly once, got %d", counter.calls.Load())
	}

	// 2. 模拟运营在后台停用该子商户账号并触发热更新通知 -> 下一次 CreatePayin 立刻被拒绝，QueryPayin 仍可放行
	static.Put("HOT_SBX_MID01", adapter.StaticAccountEntry{
		Enabled:     false,
		AdapterCode: sandbox.AdapterCode,
		Credentials: cred,
	})
	if err := mgr.NotifyChange(ctx, "account", "HOT_SBX_MID01", "admin_disable_account"); err != nil {
		t.Fatalf("NotifyChange failed: %v", err)
	}

	if _, err := dispatcher.CreatePayin(ctx, "HOT_SBX_MID01", adapter.PayinRequest{
		OrderNo:  "PI_HOT_002",
		Currency: "USD",
		Amount:   decimal.RequireFromString("50.00"),
	}); !errors.Is(err, adapter.ErrChannelDisabled) {
		t.Fatalf("expected ErrChannelDisabled immediately after hot reload, got %v", err)
	}
	if counter.calls.Load() != 2 {
		t.Fatalf("expected exactly 2 origin calls after invalidation, got %d", counter.calls.Load())
	}

	// 查单（checkStatus=false）应直接命中新缓存且正常返回，不触发第 3 次回源
	qResp, err := dispatcher.QueryPayin(ctx, "HOT_SBX_MID01", adapter.QueryPayinRequest{OrderNo: "PI_HOT_001"})
	if err != nil || qResp.ChannelOrderNo == "" {
		t.Fatalf("expected QueryPayin to succeed on disabled account, got %+v err=%v", qResp, err)
	}
	if counter.calls.Load() != 2 {
		t.Fatalf("expected QueryPayin to reuse cached disabled entry without extra origin call, got %d", counter.calls.Load())
	}
}
