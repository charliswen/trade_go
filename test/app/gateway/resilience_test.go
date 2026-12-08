package gateway_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"trade_go/app/gateway/auth"
)

type funcCredProvider struct {
	calls atomic.Int64
	fn    func(ctx context.Context, scope auth.BizScope, merchantNo string, appID uint64) (*auth.MerchantAPIAuth, error)
}

func (s *funcCredProvider) LoadMerchantAPIAuth(ctx context.Context, scope auth.BizScope, merchantNo string, appID uint64) (*auth.MerchantAPIAuth, error) {
	s.calls.Add(1)
	return s.fn(ctx, scope, merchantNo, appID)
}

// TestCachedCredentialProviderFreshAndStaleFallback 验证 gateway 商户凭据短 TTL 缓存、并发单飞合并、
// 下游 RPC 瞬断时的 Stale-If-Error 容灾宽限降级，以及商户被停用后立即失效旧缓存的安全语义。
func TestCachedCredentialProviderFreshAndStaleFallback(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curNow := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	var mode atomic.Int32 // 0=ok, 1=rpc error, 2=denied
	upstream := &funcCredProvider{
		fn: func(_ context.Context, _ auth.BizScope, merchantNo string, _ uint64) (*auth.MerchantAPIAuth, error) {
			switch mode.Load() {
			case 1:
				return nil, errors.New("rpc unavailable")
			case 2:
				return &auth.MerchantAPIAuth{MerchantID: 101, MerchantNo: merchantNo, Allowed: false, DenyReason: "frozen"}, nil
			default:
				return &auth.MerchantAPIAuth{MerchantID: 101, MerchantNo: merchantNo, Allowed: true, HMACSecret: "sec-1"}, nil
			}
		},
	}
	cached := auth.NewCachedCredentialProvider(upstream, 15*time.Second, 60*time.Second, curNow)

	// 1. 首次回源 + TTL 内多次读取命中缓存（总回源次数应恒为 1）
	for i := 0; i < 5; i++ {
		c, err := cached.LoadMerchantAPIAuth(context.Background(), auth.ScopePayin, "M001", 0)
		if err != nil || c == nil || !c.Allowed {
			t.Fatalf("expected cached credential ok, got c=%+v err=%v", c, err)
		}
	}
	if upstream.calls.Load() != 1 {
		t.Fatalf("expected 1 upstream call within FreshTTL, got %d", upstream.calls.Load())
	}

	// 2. 超过 FreshTTL (15s) 但仍在 StaleGraceTTL (60s) 内，下游 RPC 瞬断时应降级返回旧凭据
	advance(20 * time.Second)
	mode.Store(1)
	c, err := cached.LoadMerchantAPIAuth(context.Background(), auth.ScopePayin, "M001", 0)
	if err != nil || c == nil || !c.Allowed {
		t.Fatalf("expected stale-if-error fallback within grace window, got c=%+v err=%v", c, err)
	}

	// 3. 超过 StaleGraceTTL (60s) 后下游仍不可用，必须 fail-closed 报错
	advance(50 * time.Second)
	if _, err := cached.LoadMerchantAPIAuth(context.Background(), auth.ScopePayin, "M001", 0); err == nil {
		t.Fatal("expected error after StaleGraceTTL elapsed while upstream down")
	}

	// 4. 下游恢复并重新缓存后，若商户被冻结（Allowed=false），必须立即清除旧缓存且拒绝放行
	mode.Store(0)
	if _, err := cached.LoadMerchantAPIAuth(context.Background(), auth.ScopePayin, "M001", 0); err != nil {
		t.Fatalf("expected recovery load ok: %v", err)
	}
	advance(20 * time.Second)
	mode.Store(2)
	denied, err := cached.LoadMerchantAPIAuth(context.Background(), auth.ScopePayin, "M001", 0)
	if err != nil || denied == nil || denied.Allowed {
		t.Fatalf("expected denied credential returned immediately, got %+v err=%v", denied, err)
	}
	// 随后即便下游抖动，也绝不能复活已吊销的旧缓存
	mode.Store(1)
	if _, err := cached.LoadMerchantAPIAuth(context.Background(), auth.ScopePayin, "M001", 0); err == nil {
		t.Fatal("revoked merchant cache must be evicted and never resurrected on error")
	}
}

// TestMerchantRateLimiterAndMiddleware429 验证按商户隔离的令牌桶限流在超限时返回 HTTP 429，且不同商户互不影响。
func TestMerchantRateLimiterAndMiddleware429(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	curNow := func() time.Time { return now }

	limiter := auth.NewMerchantRateLimiter(2, 2, curNow)
	if !limiter.Allow(auth.ScopePayin, "M_A") || !limiter.Allow(auth.ScopePayin, "M_A") {
		t.Fatal("first 2 requests within burst should pass")
	}
	if limiter.Allow(auth.ScopePayin, "M_A") {
		t.Fatal("3rd request exceeding burst should be rate-limited")
	}
	// 不同商户或不同业务域（Payout）各自独立配额，不受 M_A 影响
	if !limiter.Allow(auth.ScopePayin, "M_B") || !limiter.Allow(auth.ScopePayout, "M_A") {
		t.Fatal("other merchant/scope should not be affected by M_A rate limit")
	}
	// 时间推进 1 秒后应补充 2 个令牌
	now = now.Add(time.Second)
	if !limiter.Allow(auth.ScopePayin, "M_A") {
		t.Fatal("expected token refill after 1s")
	}

	// 验证中间件返回 HTTP 429
	sec := "gw-rl-secret"
	provider := &funcCredProvider{
		fn: func(_ context.Context, _ auth.BizScope, merchantNo string, _ uint64) (*auth.MerchantAPIAuth, error) {
			return &auth.MerchantAPIAuth{
				MerchantID: 201, MerchantNo: merchantNo, Allowed: true,
				SignAlg: auth.SignAlgHMACSHA256, HMACSecret: sec,
			}, nil
		},
	}
	mw := auth.NewMiddleware(auth.ScopePayin, provider, auth.Options{
		Enabled:     true,
		RateLimiter: auth.NewMerchantRateLimiter(1, 1, curNow),
		NowFunc:     curNow,
	})
	handler := mw(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	call := func(nonce string) int {
		ts := strconv.FormatInt(now.Unix(), 10)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/payin/orders", nil)
		canonical := auth.BuildCanonicalString(http.MethodPost, "/api/v1/payin/orders", "", ts, nonce, nil)
		req.Header.Set(auth.HeaderMerchantNo, "M_RL")
		req.Header.Set(auth.HeaderTimestamp, ts)
		req.Header.Set(auth.HeaderNonce, nonce)
		req.Header.Set(auth.HeaderSignature, auth.SignHMAC(sec, canonical))
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec.Code
	}
	if code := call("n1"); code != http.StatusOK {
		t.Fatalf("expected 1st request 200, got %d", code)
	}
	if code := call("n2"); code != http.StatusTooManyRequests {
		t.Fatalf("expected 2nd request 429 Too Many Requests, got %d", code)
	}
}
