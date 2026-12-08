package model

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TNotifyWebhookTaskModel = (*customTNotifyWebhookTaskModel)(nil)

type (
	// TNotifyWebhookTaskModel 扩展商户异步通知任务表的原子抢占（CAS）与到期任务扫描方法，
	// 保证多副本 notify_rpc 并发部署下同一笔回调不被重复投递，且支持实例宕机后 SENDING 僵尸任务自动恢复。
	TNotifyWebhookTaskModel interface {
		tNotifyWebhookTaskModel
		// ClaimForSendingCAS 原子将待发送/等待重试（或超过 60 秒卡死的发送中）任务抢占为 SENDING(2)，并淘汰行缓存。
		ClaimForSendingCAS(ctx context.Context, task *TNotifyWebhookTask) (bool, error)
		// FindDueTaskIDs 扫描到期未投递或发送中超时的任务主键列表，供后台阶梯重试协程拉取。
		FindDueTaskIDs(ctx context.Context, limit int) ([]int64, error)
	}

	customTNotifyWebhookTaskModel struct {
		*defaultTNotifyWebhookTaskModel
	}
)

// NewTNotifyWebhookTaskModel 创建带行缓存与多副本 CAS 抢占能力的通知任务 Model。
func NewTNotifyWebhookTaskModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TNotifyWebhookTaskModel {
	return &customTNotifyWebhookTaskModel{
		defaultTNotifyWebhookTaskModel: newTNotifyWebhookTaskModel(conn, c, opts...),
	}
}

func (m *customTNotifyWebhookTaskModel) cacheKeys(task *TNotifyWebhookTask) []string {
	return []string{
		fmt.Sprintf("%s%v", cacheTNotifyWebhookTaskIdPrefix, task.Id),
		fmt.Sprintf("%s%v:%v:%v", cacheTNotifyWebhookTaskBizTypeOrderNoEventTypePrefix, task.BizType, task.OrderNo, task.EventType),
		fmt.Sprintf("%s%v", cacheTNotifyWebhookTaskNotifyNoPrefix, task.NotifyNo),
	}
}

// ClaimForSendingCAS 以数据库行级条件原子抢占投递权，防止多副本同时推送重复回调。
// 当旧实例崩溃导致任务停留在 status=2 超过 60 秒时，允许健康实例接管恢复。
func (m *customTNotifyWebhookTaskModel) ClaimForSendingCAS(ctx context.Context, task *TNotifyWebhookTask) (bool, error) {
	query := fmt.Sprintf(
		"UPDATE %s SET `status` = 2, `updated_at` = UTC_TIMESTAMP() WHERE `id` = ? AND (`status` IN (1, 4) OR (`status` = 2 AND `updated_at` <= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 60 SECOND)))",
		m.table,
	)
	res, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, query, task.Id)
	}, m.cacheKeys(task)...)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}

// FindDueTaskIDs 查询到期需重试的任务或因实例异常卡死超过 60 秒的 SENDING 任务主键列表。
func (m *customTNotifyWebhookTaskModel) FindDueTaskIDs(ctx context.Context, limit int) ([]int64, error) {
	if limit <= 0 {
		limit = 50
	}
	var ids []int64
	query := fmt.Sprintf(
		"SELECT `id` FROM %s WHERE (`status` IN (1, 4) AND `next_retry_at` <= UTC_TIMESTAMP()) OR (`status` = 2 AND `updated_at` <= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 60 SECOND)) ORDER BY `next_retry_at` ASC LIMIT ?",
		m.table,
	)
	err := m.QueryRowsNoCacheCtx(ctx, &ids, query, limit)
	return ids, err
}
