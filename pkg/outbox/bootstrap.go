package outbox

import (
	"context"
	"errors"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"trade_go/pkg/redisx"
)

// RedisStreamPublisher 基于 Redis Streams（XADD）的通用 Outbox 投递器，供所有业务域 RPC 共享复用。
type RedisStreamPublisher struct {
	client        goredis.UniversalClient
	prefix        string
	maxLen        int64
	sourceService string
}

// NewRedisStreamPublisher 创建连接到指定 Redis 地址的 Stream Outbox 投递器。
func NewRedisStreamPublisher(addrs []string, pass, prefix string) *RedisStreamPublisher {
	if strings.TrimSpace(prefix) == "" {
		prefix = DefaultStreamPrefix
	}
	var client goredis.UniversalClient
	if len(addrs) > 1 {
		client = goredis.NewClusterClient(&goredis.ClusterOptions{Addrs: addrs, Password: pass})
	} else {
		addr := "127.0.0.1:6379"
		if len(addrs) == 1 && strings.TrimSpace(addrs[0]) != "" {
			addr = strings.TrimSpace(addrs[0])
		}
		client = goredis.NewClient(&goredis.Options{Addr: addr, Password: pass})
	}
	return &RedisStreamPublisher{
		client: client,
		prefix: prefix,
		maxLen: 100000,
	}
}

// SetSourceService 设置事件来源服务标识（写入 Redis Stream 信封字段 source_service）。
func (p *RedisStreamPublisher) SetSourceService(serviceName string) {
	if p != nil {
		p.sourceService = strings.TrimSpace(serviceName)
	}
}

// BuildStreamValues 构造统一的跨条线 Redis Stream 信封字段，确保消费端始终拿到 event_id / schema_version / source_service / occurred_at。
func BuildStreamValues(ev Event, sourceService string, now time.Time) map[string]any {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	occurredAt := now.UTC()
	if !ev.NextRetryAt.IsZero() && ev.RetryCount == 0 {
		occurredAt = ev.NextRetryAt.UTC()
	}
	return map[string]any{
		"event_id":       ev.EventID,
		"topic":          ev.Topic,
		"event_key":      ev.EventKey,
		"schema_version": DefaultSchemaVersion,
		"source_service": strings.TrimSpace(sourceService),
		"occurred_at":    occurredAt.Format(time.RFC3339Nano),
		"published_at":   now.UTC().Format(time.RFC3339Nano),
		"payload":        ev.Payload,
	}
}

// Publish 将单条 Outbox 事件追加至 `<prefix><topic>` Redis Stream（兼容旧调用方）。
func (p *RedisStreamPublisher) Publish(ctx context.Context, topic, key string, payload []byte) error {
	return p.PublishEvent(ctx, Event{
		Topic:    topic,
		EventKey: key,
		Payload:  string(payload),
	})
}

// PublishEvent 以完整标准信封格式（含 event_id 与 schema_version）将 Outbox 事件追加至 `<prefix><topic>` Redis Stream。
func (p *RedisStreamPublisher) PublishEvent(ctx context.Context, ev Event) error {
	stream := p.prefix + strings.TrimSpace(ev.Topic)
	return p.client.XAdd(ctx, &goredis.XAddArgs{
		Stream: stream,
		MaxLen: p.maxLen,
		Approx: true,
		Values: BuildStreamValues(ev, p.sourceService, time.Now().UTC()),
	}).Err()
}

// Close 关闭底层 Redis 客户端连接。
func (p *RedisStreamPublisher) Close() error {
	if p != nil && p.client != nil {
		return p.client.Close()
	}
	return nil
}

// LogPublisher 将 Outbox 事件输出到结构化日志（用于无 Redis/MQ 中间件时的降级兜底）。
type LogPublisher struct {
	Service string
}

// Publish 打印 Outbox 事件摘要并返回成功。
func (p LogPublisher) Publish(_ context.Context, topic, key string, payload []byte) error {
	logx.Infof("%s outbox_relay [log_sink] topic=%s key=%s payload=%s", p.Service, topic, key, string(payload))
	return nil
}

// PublishEvent 打印含 event_id 的完整 Outbox 事件摘要并返回成功。
func (p LogPublisher) PublishEvent(_ context.Context, ev Event) error {
	logx.Infof("%s outbox_relay [log_sink] event_id=%s topic=%s key=%s payload=%s", p.Service, ev.EventID, ev.Topic, ev.EventKey, ev.Payload)
	return nil
}

// TopicHandler 定义针对特定补偿 Topic 的本地消费处理函数（例如代付异常冻结回滚补偿）。
type TopicHandler func(ctx context.Context, key string, payload []byte) error

// TopicRouterPublisher 按 Topic 路由 Outbox 事件：命中已注册的本地补偿处理器则优先执行（失败触发退避重试），
// 其余常规领域事件转发至底层 MQ/Stream Publisher。
type TopicRouterPublisher struct {
	handlers map[string]TopicHandler
	fallback Publisher
}

// NewTopicRouterPublisher 创建支持本地补偿拦截与常规事件转发的组合投递器。
func NewTopicRouterPublisher(fallback Publisher, handlers map[string]TopicHandler) *TopicRouterPublisher {
	if fallback == nil {
		fallback = LogPublisher{Service: "outbox"}
	}
	return &TopicRouterPublisher{
		handlers: handlers,
		fallback: fallback,
	}
}

// Publish 根据 Topic 选择本地补偿处理器或默认消息总线投递器。
func (p *TopicRouterPublisher) Publish(ctx context.Context, topic, key string, payload []byte) error {
	if fn, ok := p.handlers[topic]; ok && fn != nil {
		return fn(ctx, key, payload)
	}
	return p.fallback.Publish(ctx, topic, key, payload)
}

// PublishEvent 命中本地补偿 Topic 时同步执行本地处理器，否则向支持信封的底层投递器透传完整 Event（保留 event_id）。
func (p *TopicRouterPublisher) PublishEvent(ctx context.Context, ev Event) error {
	if fn, ok := p.handlers[ev.Topic]; ok && fn != nil {
		return fn(ctx, ev.EventKey, []byte(ev.Payload))
	}
	if ep, ok := p.fallback.(EnvelopePublisher); ok {
		return ep.PublishEvent(ctx, ev)
	}
	return p.fallback.Publish(ctx, ev.Topic, ev.EventKey, []byte(ev.Payload))
}

// ServiceRelayOptions 配置单个业务域 RPC 进程内置的 Outbox 中继工作器参数。
type ServiceRelayOptions struct {
	Enabled       bool                    // 是否启用后台中继（false 时不启动）
	PollInterval  time.Duration           // 空闲扫描周期（默认 5s）
	BatchSize     int                     // 单批最大捞取数（默认 100）
	MaxRetries    uint32                  // 最大重试次数（默认 8）
	StreamPrefix  string                  // Redis Stream 前缀（默认 trade:outbox:）
	TopicHandlers map[string]TopicHandler // 可选：本服务内需同步自愈处理的补偿 Topic
}

// StartServiceRelay 启动当前业务库的 Outbox 中继协程，并在配置了 Redis 时启用分布式互斥租约防多副本重复投递；
// 返回的 cleanup 函数用于进程优雅停机时释放资源。
func StartServiceRelay(ctx context.Context, serviceName string, db sqlx.SqlConn, cacheConf cache.CacheConf, opts ServiceRelayOptions) func() {
	if !opts.Enabled || db == nil {
		return func() {}
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = 5 * time.Second
	}
	if opts.BatchSize <= 0 {
		opts.BatchSize = 100
	}
	if opts.MaxRetries == 0 {
		opts.MaxRetries = 8
	}

	var (
		basePub   Publisher = LogPublisher{Service: serviceName}
		closeFns  []func()
		redisLock *redisx.Client
	)
	if len(cacheConf) > 0 && strings.TrimSpace(cacheConf[0].Host) != "" {
		rawAddrs := strings.Split(cacheConf[0].Host, ",")
		addrs := make([]string, 0, len(rawAddrs))
		for _, a := range rawAddrs {
			if t := strings.TrimSpace(a); t != "" {
				addrs = append(addrs, t)
			}
		}
		if len(addrs) > 0 {
			rp := NewRedisStreamPublisher(addrs, cacheConf[0].Pass, opts.StreamPrefix)
			rp.SetSourceService(serviceName)
			basePub = rp
			closeFns = append(closeFns, func() { _ = rp.Close() })

			redisLock = redisx.NewClient(addrs, cacheConf[0].Pass)
			closeFns = append(closeFns, func() { _ = redisLock.Close() })
		}
	}

	pub := basePub
	if len(opts.TopicHandlers) > 0 {
		pub = NewTopicRouterPublisher(basePub, opts.TopicHandlers)
	}

	worker := NewRelayWorker(NewSQLStore(db), pub, RelayConfig{
		BatchSize:      opts.BatchSize,
		PollInterval:   opts.PollInterval,
		MaxRetries:     opts.MaxRetries,
		PublishTimeout: 5 * time.Second,
		OnError: func(ev Event, err error) {
			logx.Errorf("%s outbox_relay publish failed: id=%d event_id=%s topic=%s retry=%d err=%v",
				serviceName, ev.ID, ev.EventID, ev.Topic, ev.RetryCount, err)
		},
		OnDeadLetter: func(ev Event, err error) {
			logx.Errorf("%s outbox_relay DEAD_LETTER: id=%d event_id=%s topic=%s key=%s err=%v",
				serviceName, ev.ID, ev.EventID, ev.Topic, ev.EventKey, err)
		},
	})

	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		lockKey := "outbox:relay:lock:" + serviceName
		lockTTL := opts.PollInterval * 2
		if lockTTL < 10*time.Second {
			lockTTL = 10 * time.Second
		}
		ticker := time.NewTicker(opts.PollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				if redisLock != nil {
					mu, err := redisLock.Lock(runCtx, lockKey, lockTTL)
					if errors.Is(err, redisx.ErrLockNotAcquired) {
						continue
					}
					if err != nil {
						// Redis 不可用时降级继续执行（下游消费端通过 event_id 幂等去重兜底）
						_, _ = worker.RunOnce(runCtx)
						continue
					}
					_, _ = worker.RunOnce(runCtx)
					unlockCtx, uCancel := context.WithTimeout(context.Background(), 2*time.Second)
					_ = mu.Unlock(unlockCtx)
					uCancel()
				} else {
					_, _ = worker.RunOnce(runCtx)
				}
			}
		}
	}()

	return func() {
		cancel()
		<-done
		for _, fn := range closeFns {
			fn()
		}
	}
}
