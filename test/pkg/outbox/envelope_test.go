package outbox_test

import (
	"context"
	"testing"
	"time"

	"trade_go/pkg/outbox"
)

type captureEnvelopePub struct {
	events []outbox.Event
}

func (c *captureEnvelopePub) Publish(_ context.Context, topic, key string, payload []byte) error {
	c.events = append(c.events, outbox.Event{Topic: topic, EventKey: key, Payload: string(payload)})
	return nil
}

func (c *captureEnvelopePub) PublishEvent(_ context.Context, ev outbox.Event) error {
	c.events = append(c.events, ev)
	return nil
}

type stubStore struct {
	events []outbox.Event
	sent   []uint64
}

func (s *stubStore) FetchPending(_ context.Context, _ time.Time, _ int) ([]outbox.Event, error) {
	return s.events, nil
}
func (s *stubStore) MarkSent(_ context.Context, id uint64) error {
	s.sent = append(s.sent, id)
	return nil
}
func (s *stubStore) MarkRetry(_ context.Context, _ uint64, _ uint32, _ time.Time, _ string) error {
	return nil
}
func (s *stubStore) MarkDeadLetter(_ context.Context, _ uint64, _ uint32, _ string) error {
	return nil
}

// TestBuildStreamValuesContainsIdempotencyEnvelope 验证 Redis Stream 信封完整包含 event_id / schema_version / source_service / occurred_at。
func TestBuildStreamValuesContainsIdempotencyEnvelope(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	ev := outbox.Event{
		ID:          7,
		EventID:     "EV202612110001",
		Topic:       outbox.TopicPayinSucceeded,
		EventKey:    "PI202612110001",
		Payload:     `{"order_no":"PI202612110001"}`,
		NextRetryAt: now.Add(-2 * time.Second),
	}

	vals := outbox.BuildStreamValues(ev, "payin_rpc", now)
	if vals["event_id"] != "EV202612110001" {
		t.Fatalf("missing or wrong event_id: %+v", vals)
	}
	if vals["schema_version"] != outbox.DefaultSchemaVersion {
		t.Fatalf("wrong schema_version: %+v", vals)
	}
	if vals["source_service"] != "payin_rpc" {
		t.Fatalf("wrong source_service: %+v", vals)
	}
	if vals["topic"] != outbox.TopicPayinSucceeded || vals["event_key"] != "PI202612110001" {
		t.Fatalf("wrong topic/key: %+v", vals)
	}
	if vals["occurred_at"] == "" || vals["published_at"] == "" {
		t.Fatalf("missing timestamps: %+v", vals)
	}
}

// TestRelayAndTopicRouterPreserveEventID 验证 RelayWorker 与 TopicRouterPublisher 在转发领域事件时完整保留 EventID。
func TestRelayAndTopicRouterPreserveEventID(t *testing.T) {
	capPub := &captureEnvelopePub{}
	localHandled := false
	routerPub := outbox.NewTopicRouterPublisher(capPub, map[string]outbox.TopicHandler{
		"trade.payout.freeze_rollback_required": func(_ context.Context, key string, _ []byte) error {
			localHandled = key == "PO_ROLLBACK_1"
			return nil
		},
	})

	store := &stubStore{
		events: []outbox.Event{
			{ID: 1, EventID: "EV_LOCAL_1", Topic: "trade.payout.freeze_rollback_required", EventKey: "PO_ROLLBACK_1", Payload: `{}`},
			{ID: 2, EventID: "EV_STREAM_2", Topic: outbox.TopicPayoutSucceeded, EventKey: "PO_SUCC_2", Payload: `{"order_no":"PO_SUCC_2"}`},
		},
	}

	worker := outbox.NewRelayWorker(store, routerPub, outbox.RelayConfig{BatchSize: 10})
	n, err := worker.RunOnce(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("RunOnce failed: n=%d err=%v", n, err)
	}
	if !localHandled {
		t.Fatal("expected local compensation topic handler to run")
	}
	if len(capPub.events) != 1 || capPub.events[0].EventID != "EV_STREAM_2" {
		t.Fatalf("expected forwarded event with EventID=EV_STREAM_2, got %+v", capPub.events)
	}
}
