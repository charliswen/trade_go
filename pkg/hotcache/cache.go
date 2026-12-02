// Package hotcache 提供高并发读多写少配置专用的「L1 进程内缓存 + SingleFlight + L2 Redis + Pub/Sub 多副本热更新」通用底座。
// 适用于通道配置、子商户解密凭据、通道成本规则、路由规则、错误码映射、银行编码映射与商户基础档案等读多写少场景；
// 严禁用于资金余额、冻结台账或订单状态机等强一致写路径。
package hotcache

import (
	"context"
	"encoding/json"
	"sync"
	"time"
)

// L2Store 抽象二级分布式缓存（如 Redis），用于屏蔽具体 Redis 客户端实现并便于单测替身注入。
type L2Store interface {
	Get(ctx context.Context, key string) (string, bool, error)
	Set(ctx context.Context, key string, val string, ttl time.Duration) error
	Del(ctx context.Context, keys ...string) error
}

// Invalidatable 定义支持按单键或整域清空的本地缓存接口，供热更新 Manager 统一调度。
type Invalidatable interface {
	DeleteLocal(key string)
	ClearLocal()
}

type cacheItem[V any] struct {
	val       V
	expiresAt time.Time
}

type flightCall[V any] struct {
	wg  sync.WaitGroup
	val V
	err error
}

// Options 配置单个命名空间缓存的 L1/L2 过期时间与 Redis 键前缀。
type Options struct {
	L1TTL    time.Duration // 进程内 L1 缓存兜底过期时间（默认 30s，兼顾性能与漏收广播兜底）
	L2TTL    time.Duration // 分布式 L2（Redis）缓存过期时间（默认 5m，仅在提供 L2Store 时生效）
	L2Prefix string        // L2 Redis 键前缀（例如 "hotcache:channel:cost:"）
	L2       L2Store       // 可选二级缓存实现；为空时退化为纯 L1 进程内缓存
	NowFunc  func() time.Time
}

// Cache 是一个并发安全的泛型二级缓存，内置 SingleFlight 防止热点键过期瞬间并发击穿数据库。
type Cache[V any] struct {
	mu       sync.RWMutex
	items    map[string]cacheItem[V]
	l1TTL    time.Duration
	l2TTL    time.Duration
	l2Prefix string
	l2       L2Store
	nowFunc  func() time.Time

	flightMu sync.Mutex
	flights  map[string]*flightCall[V]
}

// New 创建泛型二级缓存实例。
func New[V any](opts Options) *Cache[V] {
	l1TTL := opts.L1TTL
	if l1TTL <= 0 {
		l1TTL = 30 * time.Second
	}
	l2TTL := opts.L2TTL
	if l2TTL <= 0 {
		l2TTL = 5 * time.Minute
	}
	nowFn := opts.NowFunc
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Cache[V]{
		items:    make(map[string]cacheItem[V]),
		l1TTL:    l1TTL,
		l2TTL:    l2TTL,
		l2Prefix: opts.L2Prefix,
		l2:       opts.L2,
		nowFunc:  nowFn,
		flights:  make(map[string]*flightCall[V]),
	}
}

// GetOrLoad 按 L1 -> SingleFlight -> L2 -> 回源 loader 的顺序获取缓存值。
// 同一键并发未命中时仅放行一个请求回源，其余协程共享结果，彻底防止缓存击穿。
func (c *Cache[V]) GetOrLoad(ctx context.Context, key string, loader func(ctx context.Context) (V, error)) (V, error) {
	if val, ok := c.getLocal(key); ok {
		return val, nil
	}

	// SingleFlight 合并同 key 并发回源请求
	c.flightMu.Lock()
	if call, running := c.flights[key]; running {
		c.flightMu.Unlock()
		call.wg.Wait()
		return call.val, call.err
	}
	call := &flightCall[V]{}
	call.wg.Add(1)
	c.flights[key] = call
	c.flightMu.Unlock()

	defer func() {
		c.flightMu.Lock()
		delete(c.flights, key)
		c.flightMu.Unlock()
		call.wg.Done()
	}()

	// 二次检查 L1（防止刚进入 flight 前已有其他协程填充完毕）
	if val, ok := c.getLocal(key); ok {
		call.val = val
		return val, nil
	}

	// 查询 L2 Redis 缓存（若启用）；L2 读取失败降级回源 DB，不阻断主业务
	if c.l2 != nil {
		if raw, hit, err := c.l2.Get(ctx, c.l2Key(key)); err == nil && hit {
			var decoded V
			if uErr := json.Unmarshal([]byte(raw), &decoded); uErr == nil {
				c.setLocal(key, decoded)
				call.val = decoded
				return decoded, nil
			}
		}
	}

	val, err := loader(ctx)
	if err != nil {
		call.err = err
		return val, err
	}

	c.setLocal(key, val)
	if c.l2 != nil {
		if raw, mErr := json.Marshal(val); mErr == nil {
			_ = c.l2.Set(ctx, c.l2Key(key), string(raw), c.l2TTL)
		}
	}
	call.val = val
	return val, nil
}

// Delete 同时淘汰本地 L1 缓存与 L2 Redis 缓存中的指定键。
func (c *Cache[V]) Delete(ctx context.Context, key string) error {
	c.DeleteLocal(key)
	if c.l2 != nil {
		return c.l2.Del(ctx, c.l2Key(key))
	}
	return nil
}

// DeleteLocal 仅淘汰本进程 L1 缓存中的指定键（由本机写入或 Pub/Sub 热更新回调触发）。
func (c *Cache[V]) DeleteLocal(key string) {
	c.mu.Lock()
	delete(c.items, key)
	c.mu.Unlock()
}

// ClearLocal 清空本进程该命名空间的全部 L1 缓存条目（用于整域热更新）。
func (c *Cache[V]) ClearLocal() {
	c.mu.Lock()
	c.items = make(map[string]cacheItem[V])
	c.mu.Unlock()
}

// Len 返回当前 L1 缓存中的条目总数（含未惰性清理条目，供监控与测试使用）。
func (c *Cache[V]) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.items)
}

func (c *Cache[V]) getLocal(key string) (V, bool) {
	c.mu.RLock()
	item, ok := c.items[key]
	c.mu.RUnlock()
	if !ok {
		var zero V
		return zero, false
	}
	if !c.nowFunc().Before(item.expiresAt) {
		c.DeleteLocal(key)
		var zero V
		return zero, false
	}
	return item.val, true
}

func (c *Cache[V]) setLocal(key string, val V) {
	c.mu.Lock()
	c.items[key] = cacheItem[V]{
		val:       val,
		expiresAt: c.nowFunc().Add(c.l1TTL),
	}
	c.mu.Unlock()
}

func (c *Cache[V]) l2Key(key string) string {
	return c.l2Prefix + key
}
