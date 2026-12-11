package outbox

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// RelayConfig 定义通用 Outbox 中继工作器（RelayWorker）的调度与容错参数。
type RelayConfig struct {
	BatchSize      int                                   // 单轮最多捞取的事件数（默认 100）
	PollInterval   time.Duration                         // 空闲轮询间隔（默认 1 秒）
	MaxRetries     uint32                                // 最大投递重试次数，达到后转入死信（默认 8）
	PublishTimeout time.Duration                         // 单条事件调用 Publisher 的超时时间（默认 5 秒）
	BackoffFunc    func(retryCount uint32) time.Duration // 退避计算函数（默认采用阶梯指数退避）
	NowFunc        func() time.Time                      // 当前时间函数（便于单测注入）
	OnError        func(ev Event, err error)             // 可选：单条投递失败回调（接入日志/指标）
	OnDeadLetter   func(ev Event, err error)             // 可选：事件进入死信回调（接入运营告警）
}

// DefaultBackoff 按阶梯退避计算第 retryCount 次失败后的等待时长（5s -> 15s -> 30s -> 1m -> 5m -> 15m -> 30m -> 1h 封顶）。
func DefaultBackoff(retryCount uint32) time.Duration {
	schedule := []time.Duration{
		5 * time.Second,
		15 * time.Second,
		30 * time.Second,
		1 * time.Minute,
		5 * time.Minute,
		15 * time.Minute,
		30 * time.Minute,
		1 * time.Hour,
	}
	if retryCount == 0 {
		return schedule[0]
	}
	idx := int(retryCount - 1)
	if idx >= len(schedule) {
		return schedule[len(schedule)-1]
	}
	return schedule[idx]
}

// RelayWorker 定时扫描业务库 t_outbox_event 并可靠投递至 Kafka/MQ，供全部业务服务复用。
type RelayWorker struct {
	store     Store
	publisher Publisher
	cfg       RelayConfig
}

// NewRelayWorker 创建 Outbox 中继工作器实例，并自动填充合理默认参数。
func NewRelayWorker(store Store, publisher Publisher, cfg RelayConfig) *RelayWorker {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 100
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = time.Second
	}
	if cfg.MaxRetries == 0 {
		cfg.MaxRetries = 8
	}
	if cfg.PublishTimeout <= 0 {
		cfg.PublishTimeout = 5 * time.Second
	}
	if cfg.BackoffFunc == nil {
		cfg.BackoffFunc = DefaultBackoff
	}
	if cfg.NowFunc == nil {
		cfg.NowFunc = func() time.Time { return time.Now().UTC() }
	}
	return &RelayWorker{
		store:     store,
		publisher: publisher,
		cfg:       cfg,
	}
}

// RunOnce 执行单轮扫描与投递，返回本轮处理的事件总数。
// 单条消息投递失败不会中断同批其余消息的推进，而是按退避策略标记重试或死信。
func (w *RelayWorker) RunOnce(ctx context.Context) (int, error) {
	now := w.cfg.NowFunc().UTC()
	events, err := w.store.FetchPending(ctx, now, w.cfg.BatchSize)
	if err != nil {
		return 0, err
	}
	for _, ev := range events {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		pubCtx, cancel := context.WithTimeout(ctx, w.cfg.PublishTimeout)
		var pubErr error
		if ep, ok := w.publisher.(EnvelopePublisher); ok {
			pubErr = ep.PublishEvent(pubCtx, ev)
		} else {
			pubErr = w.publisher.Publish(pubCtx, ev.Topic, ev.EventKey, []byte(ev.Payload))
		}
		cancel()

		if pubErr == nil {
			if err := w.store.MarkSent(ctx, ev.ID); err != nil && w.cfg.OnError != nil {
				w.cfg.OnError(ev, err)
			}
			continue
		}

		if w.cfg.OnError != nil {
			w.cfg.OnError(ev, pubErr)
		}
		nextRetryCount := ev.RetryCount + 1
		if nextRetryCount >= w.cfg.MaxRetries {
			// 达到最大重试上限，转入死信并通知告警钩子
			if err := w.store.MarkDeadLetter(ctx, ev.ID, nextRetryCount, pubErr.Error()); err != nil && w.cfg.OnError != nil {
				w.cfg.OnError(ev, err)
			}
			if w.cfg.OnDeadLetter != nil {
				w.cfg.OnDeadLetter(ev, pubErr)
			}
			continue
		}
		nextAt := w.cfg.NowFunc().UTC().Add(w.cfg.BackoffFunc(nextRetryCount))
		if err := w.store.MarkRetry(ctx, ev.ID, nextRetryCount, nextAt, pubErr.Error()); err != nil && w.cfg.OnError != nil {
			w.cfg.OnError(ev, err)
		}
	}
	return len(events), nil
}

// Run 启动后台持续轮询循环直至 ctx 被取消；当单轮拉满 BatchSize 时立即继续下一轮，避免积压。
func (w *RelayWorker) Run(ctx context.Context) error {
	timer := time.NewTimer(0)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			processed, err := w.RunOnce(ctx)
			if err != nil && ctx.Err() != nil {
				return ctx.Err()
			}
			if processed >= w.cfg.BatchSize {
				// 批次打满说明仍有待处理积压，立即触发下一轮
				timer.Reset(0)
			} else {
				timer.Reset(w.cfg.PollInterval)
			}
		}
	}
}

// Deduper 抽象 Kafka/MQ 消费端幂等去重器（生产环境由 Redis SETNX 或数据库唯一键实现）。
type Deduper interface {
	// Acquire 尝试占用 eventID；返回 true 表示首次消费允许执行，false 表示已处理过应直接跳过。
	Acquire(ctx context.Context, eventID string) (bool, error)
	// Release 当消费业务处理失败时释放占用，允许 Kafka 稍后重新投递重试。
	Release(ctx context.Context, eventID string) error
}

// MemoryDeduper 基于内存哈希表的并发安全去重器，适用于单元测试与本地单机调试。
type MemoryDeduper struct {
	mu   sync.Mutex
	seen map[string]struct{}
}

// NewMemoryDeduper 创建内存幂等去重器。
func NewMemoryDeduper() *MemoryDeduper {
	return &MemoryDeduper{seen: make(map[string]struct{})}
}

// Acquire 原子检查并登记 eventID。
func (d *MemoryDeduper) Acquire(_ context.Context, eventID string) (bool, error) {
	if eventID == "" {
		return false, fmt.Errorf("outbox: empty event_id")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, exists := d.seen[eventID]; exists {
		return false, nil
	}
	d.seen[eventID] = struct{}{}
	return true, nil
}

// Release 释放失败事件的占用标记以允许重试。
func (d *MemoryDeduper) Release(_ context.Context, eventID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.seen, eventID)
	return nil
}

// ConsumeIdempotent 为下游 Kafka 消费者提供统一的幂等执行包装：
//   - 若 eventID 已成功消费过，直接返回 (skipped=true, err=nil)；
//   - 若业务处理 fn 返回错误，则自动调用 Release 允许后续重试，防止“消费失败却被误标已处理”。
func ConsumeIdempotent(ctx context.Context, deduper Deduper, eventID string, fn func(context.Context) error) (skipped bool, err error) {
	acquired, err := deduper.Acquire(ctx, eventID)
	if err != nil {
		return false, fmt.Errorf("outbox: acquire dedupe key %s: %w", eventID, err)
	}
	if !acquired {
		return true, nil
	}
	if err := fn(ctx); err != nil {
		_ = deduper.Release(ctx, eventID)
		return false, err
	}
	return false, nil
}
