// Package outbox 实现本地事务消息表（Transactional Outbox）写入能力，
// 保证业务写库与跨服务事件落盘的原子性，由异步中继任务可靠投递至 Kafka。
package outbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// Outbox 事件投递状态常量。
const (
	StatusPending    int8 = 1 // 待投递
	StatusSent       int8 = 2 // 已投递
	StatusDeadLetter int8 = 3 // 超过重试上限进入死信
)

// Event 对应核心业务库中统一的 t_outbox_event 表结构。
type Event struct {
	ID          uint64    // 自增主键
	EventID     string    // 全局唯一事件 ID（用于消费端幂等）
	Topic       string    // 目标 Kafka Topic
	EventKey    string    // Kafka 分区键（通常为订单号或商户号，保证同单有序）
	Payload     string    // JSON 格式的事件体
	Status      int8      // 投递状态（1:待投递 2:已投递 3:死信）
	RetryCount  uint32    // 已重试次数
	NextRetryAt time.Time // 下次重试时间（UTC）
	LastError   string    // 最近一次投递失败原因
}

// Execer 抽象标准库 *sql.Tx 和 *sql.DB，便于在标准 SQL 事务内写入 Outbox 事件。
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// SessionExecer 抽象 go-zero 的 sqlx.Session，便于在 sqlx.Conn.TransactCtx 事务内写入 Outbox 事件。
type SessionExecer interface {
	ExecCtx(ctx context.Context, query string, args ...any) (sql.Result, error)
}

const insertSQL = `INSERT INTO t_outbox_event (event_id, topic, event_key, payload, status, retry_count, next_retry_at)
VALUES (?, ?, ?, ?, ?, 0, ?)`

// InsertTx 在标准 *sql.Tx 事务中原子写入一条待投递的 Outbox 事件。
func InsertTx(ctx context.Context, tx Execer, eventID, topic, eventKey string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("outbox: marshal payload: %w", err)
	}
	_, err = tx.ExecContext(ctx, insertSQL, eventID, topic, eventKey, string(raw), StatusPending, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("outbox: insert event %s: %w", eventID, err)
	}
	return nil
}

// InsertSessionTx 在 go-zero sqlx.Session 事务中原子写入一条待投递的 Outbox 事件。
func InsertSessionTx(ctx context.Context, session SessionExecer, eventID, topic, eventKey string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("outbox: marshal payload: %w", err)
	}
	_, err = session.ExecCtx(ctx, insertSQL, eventID, topic, eventKey, string(raw), StatusPending, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("outbox: insert event %s: %w", eventID, err)
	}
	return nil
}

// Publisher 抽象消息投递接口（如 Kafka Producer 或 HTTP 转发器），供 Outbox Relay Worker 调用。
type Publisher interface {
	Publish(ctx context.Context, topic, key string, payload []byte) error
}
