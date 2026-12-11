package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"trade_go/pkg/outbox"
)

// RedisStreamPublisher 基于 Redis Streams（XADD）的持久化 Outbox 投递器，
// 将每个 topic 写入 `outbox:<topic>` 流中，适合开发联调与轻量级消息总线场景。
type RedisStreamPublisher struct {
	client     goredis.UniversalClient
	prefix     string
	maxLen     int64
	ownsClient bool
}

// NewRedisStreamPublisher 创建连接到指定 Redis 地址的 Stream Outbox 投递器（统一使用 trade:outbox: 前缀）。
func NewRedisStreamPublisher(addrs []string, pass, prefix string) *RedisStreamPublisher {
	if strings.TrimSpace(prefix) == "" {
		prefix = outbox.DefaultStreamPrefix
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
		client:     client,
		prefix:     prefix,
		maxLen:     100000,
		ownsClient: true,
	}
}

// Publish 将单条 Outbox 事件追加至 `<prefix><topic>` Redis Stream。
func (p *RedisStreamPublisher) Publish(ctx context.Context, topic, key string, payload []byte) error {
	return p.PublishEvent(ctx, outbox.Event{
		Topic:    topic,
		EventKey: key,
		Payload:  string(payload),
	})
}

// PublishEvent 以全仓统一信封格式（含 event_id / schema_version / source_service / occurred_at）投递至 Redis Stream。
func (p *RedisStreamPublisher) PublishEvent(ctx context.Context, ev outbox.Event) error {
	stream := p.prefix + strings.TrimSpace(ev.Topic)
	return p.client.XAdd(ctx, &goredis.XAddArgs{
		Stream: stream,
		MaxLen: p.maxLen,
		Approx: true,
		Values: outbox.BuildStreamValues(ev, "channel_job", time.Now().UTC()),
	}).Err()
}

// Close 关闭底层 Redis 客户端连接。
func (p *RedisStreamPublisher) Close() error {
	if p != nil && p.ownsClient && p.client != nil {
		return p.client.Close()
	}
	return nil
}

// HTTPBridgePublisher 将 Outbox 事件以 JSON POST 转发至外部消息桥接网关（如 Kafka REST Proxy / 内部 MQ 入口）。
type HTTPBridgePublisher struct {
	endpoint string
	token    string
	client   *http.Client
}

// NewHTTPBridgePublisher 创建 HTTP 桥接投递器。
func NewHTTPBridgePublisher(endpoint, bearerToken string, timeout time.Duration) *HTTPBridgePublisher {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &HTTPBridgePublisher{
		endpoint: strings.TrimSpace(endpoint),
		token:    strings.TrimSpace(bearerToken),
		client:   &http.Client{Timeout: timeout},
	}
}

// Publish 通过 HTTP POST 投递标准事件信封，仅当响应 2xx 时视为成功。
func (p *HTTPBridgePublisher) Publish(ctx context.Context, topic, key string, payload []byte) error {
	if p.endpoint == "" {
		return fmt.Errorf("outbox http bridge endpoint is empty")
	}
	body, err := json.Marshal(map[string]any{
		"topic":     topic,
		"event_key": key,
		"payload":   json.RawMessage(payload),
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.token != "" {
		req.Header.Set("Authorization", "Bearer "+p.token)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("outbox http bridge status %d", resp.StatusCode)
	}
	return nil
}

// LogPublisher 将 Outbox 事件输出到结构化日志（仅用于无 MQ 中间件的本地离线开发调试）。
type LogPublisher struct{}

// Publish 打印 Outbox 事件摘要并返回成功。
func (LogPublisher) Publish(_ context.Context, topic, key string, payload []byte) error {
	logx.Infof("channel_job outbox_relay [log_sink] topic=%s key=%s payload=%s", topic, key, string(payload))
	return nil
}

// NewChannelOutboxRelay 基于 trade_channel.t_outbox_event 创建标准 Outbox 中继工作器，内置失败与死信日志钩子。
func NewChannelOutboxRelay(db sqlx.SqlConn, publisher outbox.Publisher, cfg outbox.RelayConfig) *outbox.RelayWorker {
	if cfg.OnError == nil {
		cfg.OnError = func(ev outbox.Event, err error) {
			logx.Errorf("channel_job outbox_relay publish failed: id=%d event_id=%s topic=%s retry=%d err=%v",
				ev.ID, ev.EventID, ev.Topic, ev.RetryCount, err)
		}
	}
	if cfg.OnDeadLetter == nil {
		cfg.OnDeadLetter = func(ev outbox.Event, err error) {
			logx.Errorf("channel_job outbox_relay DEAD_LETTER: id=%d event_id=%s topic=%s key=%s err=%v",
				ev.ID, ev.EventID, ev.Topic, ev.EventKey, err)
		}
	}
	return outbox.NewRelayWorker(outbox.NewSQLStore(db), publisher, cfg)
}
