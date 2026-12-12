package model

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutPartialRefundModel = (*customTPayoutPartialRefundModel)(nil)

type (
	// TPayoutPartialRefundModel 扩展部分成功退回工单表的 CAS 原子流转与动态查询方法。
	TPayoutPartialRefundModel interface {
		tPayoutPartialRefundModel
		// UpdateStatusCAS 仅当数据库当前 status == expectedStatus 时更新工单内容与状态并淘汰三组行缓存。
		UpdateStatusCAS(ctx context.Context, data *TPayoutPartialRefund, expectedStatus int64) (bool, error)
		// CountRefundedByOrderNo 统计某笔代付订单已完成退回的工单数量，用于生成分次退回的递增 SubSeq。
		CountRefundedByOrderNo(ctx context.Context, orderNo string) (int64, error)
		// FindLatestOpenByOrderNo 查询指定代付单最新一条未终态（status IN (1, 2)）的部分退回工单。
		FindLatestOpenByOrderNo(ctx context.Context, orderNo string) (*TPayoutPartialRefund, error)
	}

	customTPayoutPartialRefundModel struct {
		*defaultTPayoutPartialRefundModel
	}
)

// NewTPayoutPartialRefundModel 创建带缓存与 CAS 扩展能力的部分成功退回 Model。
func NewTPayoutPartialRefundModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutPartialRefundModel {
	return &customTPayoutPartialRefundModel{
		defaultTPayoutPartialRefundModel: newTPayoutPartialRefundModel(conn, c, opts...),
	}
}

func (m *customTPayoutPartialRefundModel) cacheKeys(data *TPayoutPartialRefund) []string {
	return []string{
		fmt.Sprintf("%s%v", cacheTPayoutPartialRefundIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTPayoutPartialRefundRefundNoPrefix, data.RefundNo),
		fmt.Sprintf("%s%v", cacheTPayoutPartialRefundIdempotentKeyPrefix, data.IdempotentKey),
	}
}

// UpdateStatusCAS 以当前状态为乐观锁条件原子推进退回工单状态并淘汰行缓存。
func (m *customTPayoutPartialRefundModel) UpdateStatusCAS(ctx context.Context, data *TPayoutPartialRefund, expectedStatus int64) (bool, error) {
	query := fmt.Sprintf(
		"UPDATE %s SET `refund_amount`=?, `upstream_refund_status`=?, `upstream_verify_note`=?, `status`=?, `ledger_journal_no`=?, `fail_reason`=?, `operator_type`=?, `operator_id`=?, `reviewer_id`=?, `reviewed_at`=?, `completed_at`=?, `remark`=? WHERE `id`=? AND `status`=?",
		m.table,
	)
	res, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, query,
			data.RefundAmount,
			data.UpstreamRefundStatus,
			data.UpstreamVerifyNote,
			data.Status,
			data.LedgerJournalNo,
			data.FailReason,
			data.OperatorType,
			data.OperatorId,
			data.ReviewerId,
			data.ReviewedAt,
			data.CompletedAt,
			data.Remark,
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

// CountRefundedByOrderNo 统计指定代付单已完成部分退回（status=3）的工单数，供分次退回递增 SubSeq。
func (m *customTPayoutPartialRefundModel) CountRefundedByOrderNo(ctx context.Context, orderNo string) (int64, error) {
	var cnt int64
	query := fmt.Sprintf("SELECT COUNT(1) FROM %s WHERE `order_no` = ? AND `status` = 3", m.table)
	if err := m.QueryRowNoCacheCtx(ctx, &cnt, query, orderNo); err != nil {
		return 0, err
	}
	return cnt, nil
}

// FindLatestOpenByOrderNo 查询指定代付单最新一条待处理或待复核（status IN (1, 2)）的部分退回工单。
func (m *customTPayoutPartialRefundModel) FindLatestOpenByOrderNo(ctx context.Context, orderNo string) (*TPayoutPartialRefund, error) {
	var resp TPayoutPartialRefund
	query := fmt.Sprintf("SELECT %s FROM %s WHERE `order_no` = ? AND `status` IN (1, 2) ORDER BY `id` DESC LIMIT 1", tPayoutPartialRefundRows, m.table)
	err := m.QueryRowNoCacheCtx(ctx, &resp, query, orderNo)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &resp, nil
}
