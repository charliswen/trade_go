package model

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinDisputeModel = (*customTPayinDisputeModel)(nil)

type (
	// TPayinDisputeModel 扩展正式拒付案件表的原子状态流转 CAS 方法，防止并发结案或终态覆写。
	TPayinDisputeModel interface {
		tPayinDisputeModel
		// UpdateStatusCAS 仅当数据库当前 status == expectedStatus 时更新正式拒付案件并淘汰三组行缓存。
		UpdateStatusCAS(ctx context.Context, data *TPayinDispute, expectedStatus int64) (bool, error)
	}

	customTPayinDisputeModel struct {
		*defaultTPayinDisputeModel
	}
)

// NewTPayinDisputeModel 创建带行缓存与 CAS 扩展能力的正式拒付 Model。
func NewTPayinDisputeModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinDisputeModel {
	return &customTPayinDisputeModel{
		defaultTPayinDisputeModel: newTPayinDisputeModel(conn, c, opts...),
	}
}

func (m *customTPayinDisputeModel) cacheKeys(data *TPayinDispute) []string {
	return []string{
		fmt.Sprintf("%s%v", cacheTPayinDisputeIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTPayinDisputeDisputeNoPrefix, data.DisputeNo),
		fmt.Sprintf("%s%v:%v", cacheTPayinDisputeChannelCodeUpstreamEventIdPrefix, data.ChannelCode, data.UpstreamEventId),
	}
}

// UpdateStatusCAS 以当前 status 为乐观锁条件原子推进拒付案件状态、冲正凭证与拒付率标记，并淘汰行缓存。
func (m *customTPayinDisputeModel) UpdateStatusCAS(ctx context.Context, data *TPayinDispute, expectedStatus int64) (bool, error) {
	query := fmt.Sprintf(
		"UPDATE %s SET `status`=?, `support_evidence`=?, `evidence_status`=?, `evidence_files`=?, `evidence_submitted_at`=?, `deduct_status`=?, `ledger_journal_no`=?, `pending_deduct_no`=?, `reverse_journal_no`=?, `count_in_cb_rate`=?, `operator_id`=?, `closed_at`=? WHERE `id`=? AND `status`=?",
		m.table,
	)
	res, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, query,
			data.Status,
			data.SupportEvidence,
			data.EvidenceStatus,
			data.EvidenceFiles,
			data.EvidenceSubmittedAt,
			data.DeductStatus,
			data.LedgerJournalNo,
			data.PendingDeductNo,
			data.ReverseJournalNo,
			data.CountInCbRate,
			data.OperatorId,
			data.ClosedAt,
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
