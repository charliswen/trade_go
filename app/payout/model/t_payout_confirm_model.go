package model

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutConfirmModel = (*customTPayoutConfirmModel)(nil)

type (
	// TPayoutConfirmModel 扩展代付二次确认表的原子状态流转 CAS 方法，避免并发审批导致确认单与订单状态分裂。
	TPayoutConfirmModel interface {
		tPayoutConfirmModel
		// UpdateStatusCAS 仅当数据库当前 status == expectedStatus 时更新审批状态、审批人、渠道与原因，并淘汰三组行缓存。
		UpdateStatusCAS(ctx context.Context, data *TPayoutConfirm, expectedStatus int64) (bool, error)
		// EvictCache 淘汰二次确认单的三组行缓存（id / confirm_no / order_no）。
		EvictCache(ctx context.Context, data *TPayoutConfirm) error
	}

	customTPayoutConfirmModel struct {
		*defaultTPayoutConfirmModel
	}
)

// NewTPayoutConfirmModel 创建带行缓存与原子 CAS 方法的代付二次确认 Model。
func NewTPayoutConfirmModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutConfirmModel {
	return &customTPayoutConfirmModel{
		defaultTPayoutConfirmModel: newTPayoutConfirmModel(conn, c, opts...),
	}
}

func (m *customTPayoutConfirmModel) cacheKeys(data *TPayoutConfirm) []string {
	return []string{
		fmt.Sprintf("%s%v", cacheTPayoutConfirmIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTPayoutConfirmConfirmNoPrefix, data.ConfirmNo),
		fmt.Sprintf("%s%v", cacheTPayoutConfirmOrderNoPrefix, data.OrderNo),
	}
}

// UpdateStatusCAS 仅在当前 status == expectedStatus 时原子推进二次确认单状态，防止并发通过与拒绝同时命中。
func (m *customTPayoutConfirmModel) UpdateStatusCAS(ctx context.Context, data *TPayoutConfirm, expectedStatus int64) (bool, error) {
	query := fmt.Sprintf(
		"UPDATE %s SET `status`=?, `confirm_channel`=?, `confirmed_by`=?, `confirmed_at`=?, `reject_reason`=? WHERE `id`=? AND `status`=?",
		m.table,
	)
	res, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, query,
			data.Status,
			data.ConfirmChannel,
			data.ConfirmedBy,
			data.ConfirmedAt,
			data.RejectReason,
			data.Id,
			expectedStatus,
		)
	}, m.cacheKeys(data)...)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}

// EvictCache 主动淘汰二次确认单的三组行缓存，供本地事务更新后保持缓存一致。
func (m *customTPayoutConfirmModel) EvictCache(ctx context.Context, data *TPayoutConfirm) error {
	if data == nil {
		return nil
	}
	return m.DelCacheCtx(ctx, m.cacheKeys(data)...)
}
