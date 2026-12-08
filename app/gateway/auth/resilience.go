package auth

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// RateLimiter 抽象商户 OpenAPI 入口限流器，防止单一商户突发流量打垮下游交易或商户 RPC。
type RateLimiter interface {
	// Allow 判断指定业务域与商户的本次请求是否允许放行。
	Allow(scope BizScope, merchantNo string) bool
}

// CachedCredentialProvider 为 gateway 的商户鉴权凭据加载提供短 TTL 内存缓存、单飞合并（防击穿）
// 与下游 RPC 瞬时抖动时的陈旧宽限降级（Stale-If-Error），避免 merchant_rpc/payin_rpc 短暂抖动放大为全站不可用。
type CachedCredentialProvider struct {
	upstream      CredentialProvider
	freshTTL      time.Duration
	staleGraceTTL time.Duration
	nowFunc       func() time.Time

	mu      sync.RWMutex
	entries map[string]cachedCredEntry

	sfMu     sync.Mutex
	inFlight map[string]*credFlight
}

type cachedCredEntry struct {
	cred      *MerchantAPIAuth
	fetchedAt time.Time
}

type credFlight struct {
	done chan struct{}
	cred *MerchantAPIAuth
	err  error
}

// NewCachedCredentialProvider 创建带短 TTL（默认 15s）与容灾宽限期（默认 60s）的商户凭据缓存包装器。
func NewCachedCredentialProvider(upstream CredentialProvider, freshTTL, staleGraceTTL time.Duration, nowFunc func() time.Time) *CachedCredentialProvider {
	if freshTTL <= 0 {
		freshTTL = 15 * time.Second
	}
	if staleGraceTTL < freshTTL {
		staleGraceTTL = 60 * time.Second
	}
	if nowFunc == nil {
		nowFunc = time.Now
	}
	return &CachedCredentialProvider{
		upstream:      upstream,
		freshTTL:      freshTTL,
		staleGraceTTL: staleGraceTTL,
		nowFunc:       nowFunc,
		entries:       make(map[string]cachedCredEntry),
		inFlight:      make(map[string]*credFlight),
	}
}

// LoadMerchantAPIAuth 优先命中未过期的短 TTL 缓存；过期回源时合并并发请求，若回源遇 RPC 瞬断且陈旧缓存仍在容灾宽限期内则降级放行。
func (p *CachedCredentialProvider) LoadMerchantAPIAuth(ctx context.Context, scope BizScope, merchantNo string, appID uint64) (*MerchantAPIAuth, error) {
	key := fmt.Sprintf("%d:%s:%d", scope, merchantNo, appID)
	now := p.nowFunc()

	p.mu.RLock()
	entry, hasEntry := p.entries[key]
	p.mu.RUnlock()

	if hasEntry && now.Sub(entry.fetchedAt) < p.freshTTL {
		return entry.cred, nil
	}

	// 同 key 并发回源走 singleflight 合并，避免缓存过期瞬间击穿下游 merchant_rpc / payin_rpc
	p.sfMu.Lock()
	if fl, ok := p.inFlight[key]; ok {
		p.sfMu.Unlock()
		select {
		case <-fl.done:
			if fl.err == nil {
				return fl.cred, nil
			}
			if hasEntry && p.nowFunc().Sub(entry.fetchedAt) < p.staleGraceTTL {
				return entry.cred, nil
			}
			return nil, fl.err
		case <-ctx.Done():
			if hasEntry && p.nowFunc().Sub(entry.fetchedAt) < p.staleGraceTTL {
				return entry.cred, nil
			}
			return nil, ctx.Err()
		}
	}
	fl := &credFlight{done: make(chan struct{})}
	p.inFlight[key] = fl
	p.sfMu.Unlock()

	cred, err := p.upstream.LoadMerchantAPIAuth(ctx, scope, merchantNo, appID)
	fl.cred = cred
	fl.err = err
	close(fl.done)

	p.sfMu.Lock()
	delete(p.inFlight, key)
	p.sfMu.Unlock()

	if err != nil {
		// 下游 RPC 短暂抖动且存在有效历史凭据时，在 staleGraceTTL 宽限期内降级复用
		if hasEntry && p.nowFunc().Sub(entry.fetchedAt) < p.staleGraceTTL {
			return entry.cred, nil
		}
		return nil, err
	}

	// 仅缓存 Allowed=true 的已准入商户凭据；拒绝态不缓存，确保新建商户或解除冻结立即生效
	if cred != nil && cred.Allowed {
		p.mu.Lock()
		p.entries[key] = cachedCredEntry{
			cred:      cred,
			fetchedAt: p.nowFunc(),
		}
		p.mu.Unlock()
	} else if hasEntry {
		// 若商户刚被封禁/停用，立即清除旧缓存保证安全生效
		p.mu.Lock()
		delete(p.entries, key)
		p.mu.Unlock()
	}
	return cred, nil
}

// MerchantRateLimiter 基于纯整数纳秒令牌桶算法实现按 (scope, merchantNo) 隔离的并发安全限流器（零浮点运算）。
type MerchantRateLimiter struct {
	rps     int64
	burst   int64
	nowFunc func() time.Time

	mu      sync.Mutex
	buckets map[string]*tokenBucket
}

type tokenBucket struct {
	tokens   int64 // 剩余令牌数（放大 1e9 精度以纯整数精确累计纳秒补充速率）
	lastTime time.Time
}

const tokenScale int64 = 1_000_000_000

// NewMerchantRateLimiter 创建按商户隔离的令牌桶限流器；rps <= 0 表示不限流。
func NewMerchantRateLimiter(rps, burst int64, nowFunc func() time.Time) *MerchantRateLimiter {
	if rps <= 0 {
		return nil
	}
	if burst < rps {
		burst = rps
	}
	if nowFunc == nil {
		nowFunc = time.Now
	}
	return &MerchantRateLimiter{
		rps:     rps,
		burst:   burst,
		nowFunc: nowFunc,
		buckets: make(map[string]*tokenBucket),
	}
}

// Allow 尝试为指定业务域与商户消耗 1 个令牌；桶空时返回 false 触发 429 限流保护。
func (l *MerchantRateLimiter) Allow(scope BizScope, merchantNo string) bool {
	if l == nil || l.rps <= 0 {
		return true
	}
	key := fmt.Sprintf("%d:%s", scope, merchantNo)
	now := l.nowFunc()
	maxTokens := l.burst * tokenScale

	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok {
		// 控制桶表规模，定期清理超过 5 分钟无流量的冷商户桶防内存缓慢增长
		if len(l.buckets) >= 4096 {
			for k, existing := range l.buckets {
				if now.Sub(existing.lastTime) > 5*time.Minute {
					delete(l.buckets, k)
				}
			}
		}
		b = &tokenBucket{
			tokens:   maxTokens,
			lastTime: now,
		}
		l.buckets[key] = b
	} else if elapsed := now.Sub(b.lastTime); elapsed > 0 {
		// 补充令牌 = elapsedNs * rps（单位已与 tokenScale=1e9 对齐）
		add := elapsed.Nanoseconds() * l.rps
		if add < 0 || b.tokens+add > maxTokens {
			b.tokens = maxTokens
		} else {
			b.tokens += add
		}
		b.lastTime = now
	}

	if b.tokens < tokenScale {
		return false
	}
	b.tokens -= tokenScale
	return true
}
