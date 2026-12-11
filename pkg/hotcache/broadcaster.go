package hotcache

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	red "github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	zredis "github.com/zeromicro/go-zero/core/stores/redis"

	"trade_go/pkg/crypto"
)

const (
	// ScopeAll 表示广播清空所有已注册命名空间的 L1 缓存。
	ScopeAll = "all"
)

// InvalidationEvent 表示跨副本广播的缓存热更新失效消息。
type InvalidationEvent struct {
	SenderID string `json:"sender_id,omitempty"` // 发布实例唯一标识，订阅端用于忽略自身回环广播避免重复淘汰
	Scope    string `json:"scope"`               // 缓存域标识（如 account / channel / cost_rule / route / all）
	Key      string `json:"key"`                 // 精确键名（为空时表示清空整个 Scope 域）
	Reason   string `json:"reason"`              // 触发原因（如 admin_update / key_rotate / disable_channel）
	AtUnixMs int64  `json:"at_unix_ms"`          // 广播发出的 UTC 毫秒时间戳
}

// Broadcaster 抽象跨实例缓存失效广播通道（生产环境使用 Redis Pub/Sub，测试环境使用 MemoryBroadcaster）。
type Broadcaster interface {
	Publish(ctx context.Context, evt InvalidationEvent) error
	Subscribe(ctx context.Context, handler func(InvalidationEvent)) error
	Close() error
}

// Manager 统一管理单个服务进程内的多个命名 L1 缓存，并在后台监听跨副本热更新事件，
// 确保后台修改通道配置、密钥、成本或路由后，所有服务副本毫秒级淘汰旧缓存。
type Manager struct {
	mu          sync.RWMutex
	instanceID  string
	scopes      map[string][]Invalidatable
	broadcaster Broadcaster
	cancel      context.CancelFunc
	wg          sync.WaitGroup
}

// NewManager 创建热更新缓存协调器；broadcaster 可为 nil（退化为单机本地失效）。
func NewManager(broadcaster Broadcaster) *Manager {
	id, _ := crypto.RandomHex(8)
	return &Manager{
		instanceID:  id,
		scopes:      make(map[string][]Invalidatable),
		broadcaster: broadcaster,
	}
}

// Register 将指定命名空间的 L1 缓存注册到热更新协调器，同一 scope 可绑定多个关联缓存。
func (m *Manager) Register(scope string, target Invalidatable) {
	if m == nil || target == nil {
		return
	}
	s := strings.ToLower(strings.TrimSpace(scope))
	if s == "" {
		return
	}
	m.mu.Lock()
	m.scopes[s] = append(m.scopes[s], target)
	m.mu.Unlock()
}

// Start 启动后台热更新订阅协程（若未配置 Broadcaster 则为空操作）。
func (m *Manager) Start(parentCtx context.Context) {
	if m == nil || m.broadcaster == nil {
		return
	}
	ctx, cancel := context.WithCancel(parentCtx)
	m.cancel = cancel
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		err := m.broadcaster.Subscribe(ctx, func(evt InvalidationEvent) {
			// 忽略本实例自己发出的回环广播（NotifyChange 已同步执行过 ApplyLocal，防止二次误淘汰刚回源的新缓存）
			if evt.SenderID != "" && evt.SenderID == m.instanceID {
				return
			}
			m.ApplyLocal(evt)
		})
		if err != nil && ctx.Err() == nil {
			logx.Errorf("hotcache: subscriber exited with error: %v", err)
		}
	}()
}

// Stop 优雅停止后台热更新订阅并释放底层连接。
func (m *Manager) Stop() {
	if m == nil {
		return
	}
	if m.cancel != nil {
		m.cancel()
	}
	if m.broadcaster != nil {
		_ = m.broadcaster.Close()
	}
	m.wg.Wait()
}

// ApplyLocal 在当前进程内立即执行一次缓存淘汰逻辑（按 Scope/Key 精准淘汰或整域清空）。
func (m *Manager) ApplyLocal(evt InvalidationEvent) {
	if m == nil {
		return
	}
	scope := strings.ToLower(strings.TrimSpace(evt.Scope))
	key := strings.TrimSpace(evt.Key)

	m.mu.RLock()
	defer m.mu.RUnlock()

	if scope == "" || scope == ScopeAll {
		for _, targets := range m.scopes {
			for _, t := range targets {
				t.ClearLocal()
			}
		}
		return
	}

	targets := m.scopes[scope]
	for _, t := range targets {
		if key == "" {
			t.ClearLocal()
		} else {
			t.DeleteLocal(key)
		}
	}
}

// NotifyChange 先立即淘汰本机 L1 缓存，再通过 Broadcaster 向集群内所有其他副本广播失效事件。
func (m *Manager) NotifyChange(ctx context.Context, scope, key, reason string) error {
	if m == nil {
		return nil
	}
	evt := m.changeEvent(scope, key, reason)
	m.ApplyLocal(evt)
	return m.publish(ctx, evt)
}

// BroadcastChange 仅通知其他副本，适用于已直接修改本机状态的操作。
func (m *Manager) BroadcastChange(ctx context.Context, scope, key, reason string) error {
	if m == nil {
		return nil
	}
	return m.publish(ctx, m.changeEvent(scope, key, reason))
}

func (m *Manager) changeEvent(scope, key, reason string) InvalidationEvent {
	return InvalidationEvent{
		SenderID: m.instanceID,
		Scope:    strings.ToLower(strings.TrimSpace(scope)),
		Key:      strings.TrimSpace(key),
		Reason:   reason,
		AtUnixMs: time.Now().UTC().UnixMilli(),
	}
}

func (m *Manager) publish(ctx context.Context, evt InvalidationEvent) error {
	if m.broadcaster != nil {
		return m.broadcaster.Publish(ctx, evt)
	}
	return nil
}

// GoZeroRedisStore 将 go-zero *redis.Redis 适配为 hotcache.L2Store 接口。
type GoZeroRedisStore struct {
	rds *zredis.Redis
}

// NewGoZeroRedisStore 包装 go-zero Redis 客户端为 L2Store。
func NewGoZeroRedisStore(rds *zredis.Redis) *GoZeroRedisStore {
	return &GoZeroRedisStore{rds: rds}
}

// Get 读取 Redis 字符串缓存；key 不存在时返回 ("", false, nil)。
func (s *GoZeroRedisStore) Get(ctx context.Context, key string) (string, bool, error) {
	if s == nil || s.rds == nil {
		return "", false, nil
	}
	val, err := s.rds.GetCtx(ctx, key)
	if err == zredis.Nil {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if val == "" {
		return "", false, nil
	}
	return val, true, nil
}

// Set 写入带秒级过期时间的 Redis 字符串缓存。
func (s *GoZeroRedisStore) Set(ctx context.Context, key string, val string, ttl time.Duration) error {
	if s == nil || s.rds == nil {
		return nil
	}
	secs := int(ttl.Seconds())
	if secs <= 0 {
		secs = 60
	}
	return s.rds.SetexCtx(ctx, key, val, secs)
}

// Del 删除一个或多个 Redis 缓存键。
func (s *GoZeroRedisStore) Del(ctx context.Context, keys ...string) error {
	if s == nil || s.rds == nil || len(keys) == 0 {
		return nil
	}
	_, err := s.rds.DelCtx(ctx, keys...)
	return err
}

// RedisPubSubBroadcaster 基于 Redis Pub/Sub 实现跨副本毫秒级热更新广播（含断线自动重连）。
type RedisPubSubBroadcaster struct {
	client  red.UniversalClient
	channel string
	mu      sync.Mutex
	closed  bool
}

// NewRedisPubSubBroadcaster 创建 Redis Pub/Sub 热更新广播器；支持单节点与集群地址（逗号分隔）。
func NewRedisPubSubBroadcaster(addrs []string, password, channel string) *RedisPubSubBroadcaster {
	ch := strings.TrimSpace(channel)
	if ch == "" {
		ch = "trade:hotcache:invalidate"
	}
	client := red.NewUniversalClient(&red.UniversalOptions{
		Addrs:    addrs,
		Password: password,
	})
	return &RedisPubSubBroadcaster{
		client:  client,
		channel: ch,
	}
}

// Publish 将失效事件序列化为 JSON 并发布到 Redis Pub/Sub 频道。
func (b *RedisPubSubBroadcaster) Publish(ctx context.Context, evt InvalidationEvent) error {
	if b == nil || b.client == nil {
		return nil
	}
	payload, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return b.client.Publish(ctx, b.channel, payload).Err()
}

// Subscribe 持续订阅 Redis Pub/Sub 频道并回调 handler；连接异常时以 2 秒退避自动重连，直至 ctx 取消。
func (b *RedisPubSubBroadcaster) Subscribe(ctx context.Context, handler func(InvalidationEvent)) error {
	if b == nil || b.client == nil || handler == nil {
		return nil
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		pubsub := b.client.Subscribe(ctx, b.channel)
		ch := pubsub.Channel()
	readLoop:
		for {
			select {
			case <-ctx.Done():
				_ = pubsub.Close()
				return ctx.Err()
			case msg, ok := <-ch:
				if !ok {
					_ = pubsub.Close()
					break readLoop
				}
				var evt InvalidationEvent
				if err := json.Unmarshal([]byte(msg.Payload), &evt); err == nil {
					handler(evt)
				}
			}
		}
		// 连接断开后短暂退避重连，避免 Redis 重启期间空转打满 CPU
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// Close 关闭底层 Redis 客户端连接。
func (b *RedisPubSubBroadcaster) Close() error {
	if b == nil || b.client == nil {
		return nil
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	b.mu.Unlock()
	return b.client.Close()
}

// MemoryBroadcaster 提供纯内存多订阅者扇出广播器，用于单元测试多副本热更新与单机联调。
type MemoryBroadcaster struct {
	mu   sync.RWMutex
	subs map[int]chan InvalidationEvent
	next int
}

// NewMemoryBroadcaster 创建内存广播器实例。
func NewMemoryBroadcaster() *MemoryBroadcaster {
	return &MemoryBroadcaster{
		subs: make(map[int]chan InvalidationEvent),
	}
}

// Publish 同步向当前所有在线订阅者投递失效事件。
func (b *MemoryBroadcaster) Publish(_ context.Context, evt InvalidationEvent) error {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, ch := range b.subs {
		select {
		case ch <- evt:
		default:
		}
	}
	return nil
}

// Subscribe 注册一个新的内存订阅者并持续消费事件，直至 ctx 取消。
func (b *MemoryBroadcaster) Subscribe(ctx context.Context, handler func(InvalidationEvent)) error {
	ch := make(chan InvalidationEvent, 64)
	b.mu.Lock()
	id := b.next
	b.next++
	b.subs[id] = ch
	b.mu.Unlock()

	defer func() {
		b.mu.Lock()
		delete(b.subs, id)
		b.mu.Unlock()
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case evt := <-ch:
			handler(evt)
		}
	}
}

// Close 实现 Broadcaster 接口（内存广播器无需额外释放资源）。
func (b *MemoryBroadcaster) Close() error { return nil }
