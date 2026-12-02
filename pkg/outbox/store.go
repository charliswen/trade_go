package outbox

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

// Store 抽象本地事务消息表（t_outbox_event）的捞取与状态推进接口，便于对接真实 MySQL 与单元测试替身。
type Store interface {
	// FetchPending 拉取到期且状态为待投递（StatusPending）的最多 limit 条事件，按主键升序保证同单顺序。
	FetchPending(ctx context.Context, now time.Time, limit int) ([]Event, error)
	// MarkSent 将已成功发送至消息队列的事件标记为 StatusSent。
	MarkSent(ctx context.Context, id uint64) error
	// MarkRetry 记录一次投递失败并更新下次退避重试时间与错误摘要。
	MarkRetry(ctx context.Context, id uint64, retryCount uint32, nextRetryAt time.Time, lastErr string) error
	// MarkDeadLetter 当重试次数达到上限时将事件转入死信（StatusDeadLetter），等待人工排查或重放。
	MarkDeadLetter(ctx context.Context, id uint64, retryCount uint32, lastErr string) error
}

// SQLStore 是基于 go-zero sqlx.SqlConn 的标准 Outbox 存储实现，
// 可直接复用于全部 7 个包含统一 t_outbox_event 表结构的业务数据库。
type SQLStore struct {
	conn sqlx.SqlConn
}

// NewSQLStore 创建基于指定业务库连接的 Outbox 存储实例。
func NewSQLStore(conn sqlx.SqlConn) *SQLStore {
	return &SQLStore{conn: conn}
}

type outboxRow struct {
	ID          uint64         `db:"id"`
	EventID     string         `db:"event_id"`
	Topic       string         `db:"topic"`
	EventKey    string         `db:"event_key"`
	Payload     sql.NullString `db:"payload"`
	Status      int8           `db:"status"`
	RetryCount  uint32         `db:"retry_count"`
	NextRetryAt time.Time      `db:"next_retry_at"`
	LastError   sql.NullString `db:"last_error"`
}

// FetchPending 查询到期未投递的 Outbox 事件（使用 idx_status_retry 联合索引）。
func (s *SQLStore) FetchPending(ctx context.Context, now time.Time, limit int) ([]Event, error) {
	if limit <= 0 {
		limit = 100
	}
	const q = `SELECT id, event_id, topic, event_key, payload, status, retry_count, next_retry_at, last_error
		FROM t_outbox_event
		WHERE status = ? AND next_retry_at <= ?
		ORDER BY id ASC
		LIMIT ?`
	var rows []outboxRow
	if err := s.conn.QueryRowsCtx(ctx, &rows, q, StatusPending, now.UTC(), limit); err != nil {
		return nil, fmt.Errorf("outbox: fetch pending: %w", err)
	}
	events := make([]Event, 0, len(rows))
	for _, r := range rows {
		events = append(events, Event{
			ID:          r.ID,
			EventID:     r.EventID,
			Topic:       r.Topic,
			EventKey:    r.EventKey,
			Payload:     r.Payload.String,
			Status:      r.Status,
			RetryCount:  r.RetryCount,
			NextRetryAt: r.NextRetryAt,
			LastError:   r.LastError.String,
		})
	}
	return events, nil
}

// MarkSent 仅对仍处于待投递状态的记录执行状态迁移，防止并发重复改写。
func (s *SQLStore) MarkSent(ctx context.Context, id uint64) error {
	const q = `UPDATE t_outbox_event SET status = ?, last_error = '' WHERE id = ? AND status = ?`
	if _, err := s.conn.ExecCtx(ctx, q, StatusSent, id, StatusPending); err != nil {
		return fmt.Errorf("outbox: mark sent id=%d: %w", id, err)
	}
	return nil
}

// MarkRetry 递增重试计数、设置退避后的下次调度时间，并截断保存最近一次错误信息。
func (s *SQLStore) MarkRetry(ctx context.Context, id uint64, retryCount uint32, nextRetryAt time.Time, lastErr string) error {
	const q = `UPDATE t_outbox_event SET retry_count = ?, next_retry_at = ?, last_error = ? WHERE id = ? AND status = ?`
	if _, err := s.conn.ExecCtx(ctx, q, retryCount, nextRetryAt.UTC(), truncateErr(lastErr), id, StatusPending); err != nil {
		return fmt.Errorf("outbox: mark retry id=%d: %w", id, err)
	}
	return nil
}

// MarkDeadLetter 将多次投递失败的事件标记为死信状态，不再参与常规轮询。
func (s *SQLStore) MarkDeadLetter(ctx context.Context, id uint64, retryCount uint32, lastErr string) error {
	const q = `UPDATE t_outbox_event SET status = ?, retry_count = ?, last_error = ? WHERE id = ? AND status = ?`
	if _, err := s.conn.ExecCtx(ctx, q, StatusDeadLetter, retryCount, truncateErr(lastErr), id, StatusPending); err != nil {
		return fmt.Errorf("outbox: mark dead-letter id=%d: %w", id, err)
	}
	return nil
}

// truncateErr 截断超长错误栈，避免异常大报文撑爆 last_error 列。
func truncateErr(msg string) string {
	const maxLen = 1000
	if len(msg) <= maxLen {
		return msg
	}
	return msg[:maxLen]
}
