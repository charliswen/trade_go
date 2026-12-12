package model

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TNotifyPayoutTaskModel = (*customTNotifyPayoutTaskModel)(nil)

type (
	// TNotifyPayoutTaskModel 扩展代付域商户异步通知任务表的多副本原子抢占（CAS）与到期任务扫描能力，
	// 与代收域物理分表及调度隔离，确保代收高频波动不影响代付回调及时性。
	TNotifyPayoutTaskModel interface {
		tNotifyPayoutTaskModel
		// ClaimForSendingCAS 原子将待发送/等待重试（或超过 60 秒卡死的发送中）任务抢占为 SENDING(2)，并淘汰行缓存。
		ClaimForSendingCAS(ctx context.Context, task *TNotifyPayoutTask) (bool, error)
		// FindDueTaskIDs 扫描到期未投递或发送中超时的任务主键列表，供后台代付域阶梯重试协程拉取。
		FindDueTaskIDs(ctx context.Context, limit int) ([]uint64, error)
	}

	customTNotifyPayoutTaskModel struct {
		*defaultTNotifyPayoutTaskModel
	}
)

// NewTNotifyPayoutTaskModel 创建带行缓存与多副本 CAS 抢占能力的代付域通知任务 Model。
func NewTNotifyPayoutTaskModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TNotifyPayoutTaskModel {
	return &customTNotifyPayoutTaskModel{
		defaultTNotifyPayoutTaskModel: newTNotifyPayoutTaskModel(conn, c, opts...),
	}
}

func (m *customTNotifyPayoutTaskModel) cacheKeys(task *TNotifyPayoutTask) []string {
	return []string{
		fmt.Sprintf("%s%v", cacheTNotifyPayoutTaskIdPrefix, task.Id),
		fmt.Sprintf("%s%v:%v:%v", cacheTNotifyPayoutTaskBizTypeOrderNoEventTypePrefix, task.BizType, task.OrderNo, task.EventType),
		fmt.Sprintf("%s%v", cacheTNotifyPayoutTaskNotifyNoPrefix, task.NotifyNo),
	}
}

// ClaimForSendingCAS 以数据库行级条件原子抢占投递权，防止多副本同时推送重复回调。
// 当旧实例崩溃导致任务停留在 status=2 超过 60 秒时，允许健康实例接管恢复。
func (m *customTNotifyPayoutTaskModel) ClaimForSendingCAS(ctx context.Context, task *TNotifyPayoutTask) (bool, error) {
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

// FindDueTaskIDs 查询代付域到期需重试或因实例异常卡死超过 60 秒的 SENDING 任务主键列表。
func (m *customTNotifyPayoutTaskModel) FindDueTaskIDs(ctx context.Context, limit int) ([]uint64, error) {
	if limit <= 0 {
		limit = 50
	}
	var ids []uint64
	query := fmt.Sprintf(
		"SELECT `id` FROM %s WHERE (`status` IN (1, 4) AND `next_retry_at` <= UTC_TIMESTAMP()) OR (`status` = 2 AND `updated_at` <= DATE_SUB(UTC_TIMESTAMP(), INTERVAL 60 SECOND)) ORDER BY `next_retry_at` ASC LIMIT ?",
		m.table,
	)
	err := m.QueryRowsNoCacheCtx(ctx, &ids, query, limit)
	return ids, err
}
