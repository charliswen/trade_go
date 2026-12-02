package outbox_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/charliswen/trade_go/pkg/outbox"
)

// memoryStore 是 outbox.Store 的线程安全内存替身，用于离线验证 RelayWorker 状态流转。
type memoryStore struct {
	mu     sync.Mutex
	events map[uint64]*outbox.Event
	order  []uint64
}

func newMemoryStore(evs ...outbox.Event) *memoryStore {
	s := &memoryStore{
		events: make(map[uint64]*outbox.Event, len(evs)),
		order:  make([]uint64, 0, len(evs)),
	}
	for i := range evs {
		cp := evs[i]
		s.events[cp.ID] = &cp
		s.order = append(s.order, cp.ID)
	}
	return s
}

func (s *memoryStore) FetchPending(_ context.Context, now time.Time, limit int) ([]outbox.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]outbox.Event, 0, limit)
	for _, id := range s.order {
		ev := s.events[id]
		if ev.Status == outbox.StatusPending && !ev.NextRetryAt.After(now) {
			out = append(out, *ev)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (s *memoryStore) MarkSent(_ context.Context, id uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ev := s.events[id]
	ev.Status = outbox.StatusSent
	ev.LastError = ""
	return nil
}

func (s *memoryStore) MarkRetry(_ context.Context, id uint64, retryCount uint32, nextRetryAt time.Time, lastErr string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ev := s.events[id]
	ev.RetryCount = retryCount
	ev.NextRetryAt = nextRetryAt
	ev.LastError = lastErr
	return nil
}

func (s *memoryStore) MarkDeadLetter(_ context.Context, id uint64, retryCount uint32, lastErr string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ev := s.events[id]
	ev.Status = outbox.StatusDeadLetter
	ev.RetryCount = retryCount
	ev.LastError = lastErr
	return nil
}

type funcPublisher func(ctx context.Context, topic, key string, payload []byte) error

func (f funcPublisher) Publish(ctx context.Context, topic, key string, payload []byte) error {
	return f(ctx, topic, key, payload)
}

// TestRelayWorkerSuccessRetryAndDeadLetter 验证 Outbox RelayWorker 的三条核心路径：
// 1. 正常事件投递成功后置 StatusSent；
// 2. 瞬时失败事件按退避策略记录重试并在到期后再次投递；
// 3. 达到 MaxRetries 上限后转入 StatusDeadLetter 并触发告警回调。
func TestRelayWorkerSuccessRetryAndDeadLetter(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store := newMemoryStore(
		outbox.Event{ID: 1, EventID: "EV001", Topic: "trade.payin.paid", EventKey: "PI001", Payload: `{"ok":1}`, Status: outbox.StatusPending, NextRetryAt: now},
		outbox.Event{ID: 2, EventID: "EV002", Topic: "trade.payout.settled", EventKey: "PO001", Payload: `{"ok":2}`, Status: outbox.StatusPending, NextRetryAt: now},
	)

	var published []string
	var deadLetters []string
	pub := funcPublisher(func(_ context.Context, topic, key string, _ []byte) error {
		if key == "PO001" {
			return errors.New("kafka broker unavailable")
		}
		published = append(published, topic+":"+key)
		return nil
	})

	worker := outbox.NewRelayWorker(store, pub, outbox.RelayConfig{
		BatchSize:    10,
		MaxRetries:   2,
		NowFunc:      func() time.Time { return now },
		BackoffFunc:  func(uint32) time.Duration { return 10 * time.Second },
		OnDeadLetter: func(ev outbox.Event, _ error) { deadLetters = append(deadLetters, ev.EventID) },
	})

	// 第 1 轮：EV001 成功，EV002 首次失败进入 10 秒后重试
	n, err := worker.RunOnce(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("round 1 unexpected: n=%d err=%v", n, err)
	}
	if len(published) != 1 || store.events[1].Status != outbox.StatusSent {
		t.Fatalf("expected EV001 sent, got status=%d published=%v", store.events[1].Status, published)
	}
	if store.events[2].Status != outbox.StatusPending || store.events[2].RetryCount != 1 {
		t.Fatalf("expected EV002 pending retry=1, got %+v", store.events[2])
	}

	// 未到退避时间前不应重复捞取 EV002
	now = now.Add(5 * time.Second)
	n, err = worker.RunOnce(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("expected 0 events before backoff expires, got n=%d err=%v", n, err)
	}

	// 退避到期后第 2 次失败达到 MaxRetries=2，转入死信并触发 OnDeadLetter
	now = now.Add(10 * time.Second)
	n, err = worker.RunOnce(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("round 2 unexpected: n=%d err=%v", n, err)
	}
	if store.events[2].Status != outbox.StatusDeadLetter || len(deadLetters) != 1 || deadLetters[0] != "EV002" {
		t.Fatalf("expected EV002 dead-lettered, got ev=%+v deadLetters=%v", store.events[2], deadLetters)
	}
}

// TestConsumeIdempotent 验证消费端幂等包装器：
// 处理失败时释放去重键允许后续重试，处理成功后重复投递同一 event_id 直接幂等跳过。
func TestConsumeIdempotent(t *testing.T) {
	deduper := outbox.NewMemoryDeduper()
	calls := 0

	// 第一次执行模拟下游故障，应释放去重键允许重试
	skipped, err := outbox.ConsumeIdempotent(context.Background(), deduper, "EV-RETRY-1", func(context.Context) error {
		calls++
		return errors.New("db timeout")
	})
	if err == nil || skipped || calls != 1 {
		t.Fatalf("first failed attempt unexpected: skipped=%v err=%v calls=%d", skipped, err, calls)
	}

	// 第二次重试成功
	skipped, err = outbox.ConsumeIdempotent(context.Background(), deduper, "EV-RETRY-1", func(context.Context) error {
		calls++
		return nil
	})
	if err != nil || skipped || calls != 2 {
		t.Fatalf("second success attempt unexpected: skipped=%v err=%v calls=%d", skipped, err, calls)
	}

	// 第三次重复投递应幂等跳过，不再调用业务逻辑
	skipped, err = outbox.ConsumeIdempotent(context.Background(), deduper, "EV-RETRY-1", func(context.Context) error {
		calls++
		return nil
	})
	if err != nil || !skipped || calls != 2 {
		t.Fatalf("third duplicate attempt should skip: skipped=%v err=%v calls=%d", skipped, err, calls)
	}
}
