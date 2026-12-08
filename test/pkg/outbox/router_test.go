package outbox_test

import (
	"context"
	"errors"
	"testing"

	"trade_go/pkg/outbox"
)

type capturePublisher struct {
	topics []string
}

func (c *capturePublisher) Publish(_ context.Context, topic, _ string, _ []byte) error {
	c.topics = append(c.topics, topic)
	return nil
}

// TestTopicRouterPublisher 验证补偿 Topic 精准路由到本地自愈处理器、失败时向上抛错触发退避重试，其余领域事件正常转发默认总线。
func TestTopicRouterPublisher(t *testing.T) {
	fallback := &capturePublisher{}
	handled := 0
	failOnce := true

	router := outbox.NewTopicRouterPublisher(fallback, map[string]outbox.TopicHandler{
		"trade.payout.freeze_rollback_required": func(_ context.Context, _ string, _ []byte) error {
			handled++
			if failOnce {
				failOnce = false
				return errors.New("ledger temporary unavailable")
			}
			return nil
		},
	})

	if err := router.Publish(context.Background(), "trade.payout.freeze_rollback_required", "PO1", []byte(`{}`)); err == nil {
		t.Fatal("expected first compensation attempt error to trigger outbox backoff retry")
	}
	if err := router.Publish(context.Background(), "trade.payout.freeze_rollback_required", "PO1", []byte(`{}`)); err != nil {
		t.Fatalf("expected second compensation attempt to succeed, got %v", err)
	}
	if err := router.Publish(context.Background(), "trade.payout.succeeded", "PO2", []byte(`{}`)); err != nil {
		t.Fatalf("expected normal domain topic forwarded to fallback, got %v", err)
	}
	if handled != 2 || len(fallback.topics) != 1 || fallback.topics[0] != "trade.payout.succeeded" {
		t.Fatalf("unexpected routing result: handled=%d fallback=%v", handled, fallback.topics)
	}
}
