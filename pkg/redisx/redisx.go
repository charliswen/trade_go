// Package redisx 提供面向支付业务封装的 Redis 通用工具包：
// 1. 分布式互斥锁（SET NX PX + Lua Token 原子释放与续租，防误删他人锁）；
// 2. 泛型 JSON 缓存读写与幂等防重去重键（TryAcquireOnce）；
// 3. 原子滑动窗口限流/频控计数器（AllowSlidingWindow，适用于网关限流、风控频控与通道熔断）。
// 同时内置 MemoryBackend 内存替身，便于所有微服务在无外部 Redis 依赖下编写确定性单元测试。
package redisx

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	red "github.com/redis/go-redis/v9"

	"trade_go/pkg/crypto"
)

var (
	// ErrLockNotAcquired 表示目标分布式锁已被其他节点或协程持有。
	ErrLockNotAcquired = errors.New("redisx: distributed lock not acquired")
)

// Lua 脚本：仅当锁当前值等于持锁人 Token 时才执行删除，防止超时后误释放他人新加的锁。
var luaUnlockScript = red.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
end
return 0
`)

// Lua 脚本：仅当锁当前值等于持锁人 Token 时才延长过期时间。
var luaRenewScript = red.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("PEXPIRE", KEYS[1], ARGV[2])
end
return 0
`)

// Lua 脚本：原子滑动窗口限流（清除过期成员 -> 统计窗口内数量 -> 未超限时写入本次请求并刷新过期时间）。
var luaSlidingWindowScript = red.NewScript(`
local key = KEYS[1]
local now_ms = tonumber(ARGV[1])
local window_ms = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])
local member = ARGV[4]

redis.call("ZREMRANGEBYSCORE", key, 0, now_ms - window_ms)
local count = redis.call("ZCARD", key)
if count >= limit then
	return {0, count}
end
redis.call("ZADD", key, now_ms, member)
redis.call("PEXPIRE", key, window_ms + 1000)
return {1, count + 1}
`)

// Backend 抽象底层 Redis 原子操作能力，生产环境使用 UniversalClientBackend，测试环境使用 MemoryBackend。
type Backend interface {
	Get(ctx context.Context, key string) (string, bool, error)
	Set(ctx context.Context, key, val string, ttl time.Duration) error
	SetNX(ctx context.Context, key, val string, ttl time.Duration) (bool, error)
	Del(ctx context.Context, keys ...string) error
	UnlockIfMatch(ctx context.Context, key, token string) (bool, error)
	RenewIfMatch(ctx context.Context, key, token string, ttl time.Duration) (bool, error)
	AllowSlidingWindow(ctx context.Context, key string, limit int64, window time.Duration, now time.Time, member string) (bool, int64, error)
	Ping(ctx context.Context) error
	Close() error
}

// Client 是面向业务服务暴露的统一 Redis 工具入口。
type Client struct {
	backend Backend
	nowFunc func() time.Time
}

// NewClient 基于节点地址（支持单节点与集群）与密码创建生产级 Redis 工具客户端。
func NewClient(addrs []string, password string) *Client {
	return WrapUniversalClient(NewUniversalClient(addrs, password, false, false))
}

// NewUniversalClient 按配置连接 Redis 单节点或集群。TLS 使用系统信任链校验服务器证书。
func NewUniversalClient(addrs []string, password string, useTLS, cluster bool) red.UniversalClient {
	opts := &red.UniversalOptions{Addrs: addrs, Password: password, IsClusterMode: cluster}
	if useTLS {
		opts.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	return red.NewUniversalClient(opts)
}

// WrapUniversalClient 包装已有的 go-redis UniversalClient。
func WrapUniversalClient(uc red.UniversalClient) *Client {
	return &Client{
		backend: &universalBackend{client: uc},
		nowFunc: time.Now,
	}
}

// NewWithBackend 使用自定义 Backend（如 NewMemoryBackend）创建客户端，便于离线单元测试。
func NewWithBackend(backend Backend, nowFunc func() time.Time) *Client {
	if nowFunc == nil {
		nowFunc = time.Now
	}
	return &Client{
		backend: backend,
		nowFunc: nowFunc,
	}
}

// Ping 探测底层 Redis 连接存活状态（用于 /readyz 健康探针检查）。
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.backend == nil {
		return errors.New("redisx: nil client")
	}
	return c.backend.Ping(ctx)
}

// Close 释放底层 Redis 连接资源。
func (c *Client) Close() error {
	if c == nil || c.backend == nil {
		return nil
	}
	return c.backend.Close()
}

// Mutex 表示一把已成功获取的分布式互斥锁句柄，持有唯一随机 Token 以确保安全释放与续租。
type Mutex struct {
	client *Client
	key    string
	token  string
}

// Lock 尝试原子获取指定 key 的分布式互斥锁；若锁已被占用则返回 ErrLockNotAcquired。
func (c *Client) Lock(ctx context.Context, key string, ttl time.Duration) (*Mutex, error) {
	if c == nil || c.backend == nil {
		return nil, errors.New("redisx: nil client")
	}
	if strings.TrimSpace(key) == "" || ttl <= 0 {
		return nil, errors.New("redisx: key and positive ttl required")
	}
	token, err := crypto.RandomHex(16)
	if err != nil {
		return nil, fmt.Errorf("redisx: generate lock token: %w", err)
	}
	ok, err := c.backend.SetNX(ctx, key, token, ttl)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrLockNotAcquired
	}
	return &Mutex{
		client: c,
		key:    key,
		token:  token,
	}, nil
}

// Unlock 使用原子 Token 比对释放锁，绝不误删已过期并被其他节点重新获取的新锁。
func (m *Mutex) Unlock(ctx context.Context) error {
	if m == nil || m.client == nil || m.client.backend == nil {
		return nil
	}
	_, err := m.client.backend.UnlockIfMatch(ctx, m.key, m.token)
	return err
}

// Renew 对当前持有的分布式锁原子续租；若锁已过期或被其他节点接管则返回 false。
func (m *Mutex) Renew(ctx context.Context, ttl time.Duration) (bool, error) {
	if m == nil || m.client == nil || m.client.backend == nil {
		return false, nil
	}
	if ttl <= 0 {
		return false, errors.New("redisx: positive ttl required for renew")
	}
	return m.client.backend.RenewIfMatch(ctx, m.key, m.token, ttl)
}

// WithLock 获取分布式锁并在回调执行完成后自动安全释放（使用独立后台上下文兜底释放，防止业务 ctx 取消导致锁泄漏）。
func (c *Client) WithLock(ctx context.Context, key string, ttl time.Duration, fn func(ctx context.Context) error) error {
	mu, err := c.Lock(ctx, key, ttl)
	if err != nil {
		return err
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = mu.Unlock(unlockCtx)
	}()
	return fn(ctx)
}

// TryAcquireOnce 原子设置幂等防重键（SET NX EX），首次调用返回 true，TTL 内重复调用返回 false。
func (c *Client) TryAcquireOnce(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	if c == nil || c.backend == nil {
		return false, errors.New("redisx: nil client")
	}
	if strings.TrimSpace(key) == "" || ttl <= 0 {
		return false, errors.New("redisx: key and positive ttl required")
	}
	return c.backend.SetNX(ctx, key, "1", ttl)
}

// Del 删除一个或多个 Redis 键。
func (c *Client) Del(ctx context.Context, keys ...string) error {
	if c == nil || c.backend == nil || len(keys) == 0 {
		return nil
	}
	return c.backend.Del(ctx, keys...)
}

// AllowSlidingWindow 执行原子滑动窗口限流检查：统计最近 window 时长内的请求数，
// 若未达到 limit 则放行并计入本次请求（返回 allowed=true 及最新计数）；否则拒绝（allowed=false）。
func (c *Client) AllowSlidingWindow(ctx context.Context, key string, limit int64, window time.Duration) (bool, int64, error) {
	if c == nil || c.backend == nil {
		return false, 0, errors.New("redisx: nil client")
	}
	if strings.TrimSpace(key) == "" || limit <= 0 || window <= 0 {
		return false, 0, errors.New("redisx: key, positive limit and positive window required")
	}
	now := c.nowFunc()
	nonce, err := crypto.RandomHex(8)
	if err != nil {
		return false, 0, err
	}
	member := fmt.Sprintf("%d:%s", now.UnixNano(), nonce)
	return c.backend.AllowSlidingWindow(ctx, key, limit, window, now, member)
}

// SetJSON 将任意可序列化对象编码为 JSON 并写入 Redis 缓存。
func SetJSON[T any](ctx context.Context, c *Client, key string, val T, ttl time.Duration) error {
	if c == nil || c.backend == nil {
		return errors.New("redisx: nil client")
	}
	raw, err := json.Marshal(val)
	if err != nil {
		return fmt.Errorf("redisx: marshal json: %w", err)
	}
	return c.backend.Set(ctx, key, string(raw), ttl)
}

// GetJSON 从 Redis 读取并反序列化泛型对象；键不存在时返回 (zero, false, nil)。
func GetJSON[T any](ctx context.Context, c *Client, key string) (T, bool, error) {
	var zero T
	if c == nil || c.backend == nil {
		return zero, false, errors.New("redisx: nil client")
	}
	raw, ok, err := c.backend.Get(ctx, key)
	if err != nil || !ok {
		return zero, false, err
	}
	var out T
	if uErr := json.Unmarshal([]byte(raw), &out); uErr != nil {
		return zero, false, fmt.Errorf("redisx: unmarshal json: %w", uErr)
	}
	return out, true, nil
}

// --- 生产 go-redis Backend ---

type universalBackend struct {
	client red.UniversalClient
}

func (b *universalBackend) Get(ctx context.Context, key string) (string, bool, error) {
	val, err := b.client.Get(ctx, key).Result()
	if errors.Is(err, red.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return val, true, nil
}

func (b *universalBackend) Set(ctx context.Context, key, val string, ttl time.Duration) error {
	return b.client.Set(ctx, key, val, ttl).Err()
}

func (b *universalBackend) SetNX(ctx context.Context, key, val string, ttl time.Duration) (bool, error) {
	return b.client.SetNX(ctx, key, val, ttl).Result()
}

func (b *universalBackend) Del(ctx context.Context, keys ...string) error {
	return b.client.Del(ctx, keys...).Err()
}

func (b *universalBackend) UnlockIfMatch(ctx context.Context, key, token string) (bool, error) {
	n, err := luaUnlockScript.Run(ctx, b.client, []string{key}, token).Int64()
	return n > 0, err
}

func (b *universalBackend) RenewIfMatch(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	n, err := luaRenewScript.Run(ctx, b.client, []string{key}, token, ttl.Milliseconds()).Int64()
	return n > 0, err
}

func (b *universalBackend) AllowSlidingWindow(ctx context.Context, key string, limit int64, window time.Duration, now time.Time, member string) (bool, int64, error) {
	res, err := luaSlidingWindowScript.Run(ctx, b.client, []string{key},
		now.UnixMilli(), window.Milliseconds(), limit, member).Int64Slice()
	if err != nil {
		return false, 0, err
	}
	if len(res) < 2 {
		return false, 0, errors.New("redisx: unexpected sliding window lua response")
	}
	return res[0] == 1, res[1], nil
}

func (b *universalBackend) Ping(ctx context.Context) error {
	return b.client.Ping(ctx).Err()
}

func (b *universalBackend) Close() error {
	return b.client.Close()
}

// --- 并发安全内存 Backend（用于离线单测）---

type memKV struct {
	val       string
	expiresAt time.Time
}

type memZItem struct {
	member  string
	scoreMs int64
}

// MemoryBackend 提供与 Redis 语义一致的内存替身（支持 TTL、Token 原子锁释放/续租与滑动窗口）。
type MemoryBackend struct {
	mu      sync.Mutex
	kv      map[string]memKV
	zsets   map[string][]memZItem
	nowFunc func() time.Time
}

// NewMemoryBackend 创建并发安全的内存 Redis 替身。
func NewMemoryBackend(nowFunc func() time.Time) *MemoryBackend {
	if nowFunc == nil {
		nowFunc = time.Now
	}
	return &MemoryBackend{
		kv:      make(map[string]memKV),
		zsets:   make(map[string][]memZItem),
		nowFunc: nowFunc,
	}
}

func (m *MemoryBackend) getAliveLocked(key string) (memKV, bool) {
	item, ok := m.kv[key]
	if !ok {
		return memKV{}, false
	}
	if !item.expiresAt.IsZero() && !m.nowFunc().Before(item.expiresAt) {
		delete(m.kv, key)
		return memKV{}, false
	}
	return item, true
}

func (m *MemoryBackend) Get(_ context.Context, key string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.getAliveLocked(key)
	if !ok {
		return "", false, nil
	}
	return item.val, true, nil
}

func (m *MemoryBackend) Set(_ context.Context, key, val string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var exp time.Time
	if ttl > 0 {
		exp = m.nowFunc().Add(ttl)
	}
	m.kv[key] = memKV{val: val, expiresAt: exp}
	return nil
}

func (m *MemoryBackend) SetNX(_ context.Context, key, val string, ttl time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.getAliveLocked(key); ok {
		return false, nil
	}
	var exp time.Time
	if ttl > 0 {
		exp = m.nowFunc().Add(ttl)
	}
	m.kv[key] = memKV{val: val, expiresAt: exp}
	return true, nil
}

func (m *MemoryBackend) Del(_ context.Context, keys ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range keys {
		delete(m.kv, k)
		delete(m.zsets, k)
	}
	return nil
}

func (m *MemoryBackend) UnlockIfMatch(_ context.Context, key, token string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.getAliveLocked(key)
	if !ok || item.val != token {
		return false, nil
	}
	delete(m.kv, key)
	return true, nil
}

func (m *MemoryBackend) RenewIfMatch(_ context.Context, key, token string, ttl time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.getAliveLocked(key)
	if !ok || item.val != token {
		return false, nil
	}
	item.expiresAt = m.nowFunc().Add(ttl)
	m.kv[key] = item
	return true, nil
}

func (m *MemoryBackend) AllowSlidingWindow(_ context.Context, key string, limit int64, window time.Duration, now time.Time, member string) (bool, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	nowMs := now.UnixMilli()
	cutoff := nowMs - window.Milliseconds()
	existing := m.zsets[key]
	kept := existing[:0]
	for _, it := range existing {
		if it.scoreMs > cutoff {
			kept = append(kept, it)
		}
	}
	if int64(len(kept)) >= limit {
		m.zsets[key] = kept
		return false, int64(len(kept)), nil
	}
	kept = append(kept, memZItem{member: member, scoreMs: nowMs})
	m.zsets[key] = kept
	return true, int64(len(kept)), nil
}

func (m *MemoryBackend) Ping(_ context.Context) error { return nil }

func (m *MemoryBackend) Close() error { return nil }
