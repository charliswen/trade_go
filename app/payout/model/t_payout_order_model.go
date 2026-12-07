package model

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutOrderModel = (*customTPayoutOrderModel)(nil)

type (
	// TPayoutOrderModel 扩展代付主订单表的原子状态机 CAS 与部分成功退回防超退更新方法。
	TPayoutOrderModel interface {
		tPayoutOrderModel
		// UpdateStatusCAS 以当前状态为乐观锁条件原子推进代付状态并同步淘汰三组行缓存，返回是否命中更新。
		UpdateStatusCAS(ctx context.Context, order *TPayoutOrder, expectedStatus int64) (bool, error)
		// RecordPartialRefundCAS 原子累加部分成功已退金额并扣减待退余额（防并发超退）且淘汰行缓存。
		RecordPartialRefundCAS(ctx context.Context, order *TPayoutOrder, refundDelta decimal.Decimal, finalRefundStatus int64) (bool, error)
	}

	customTPayoutOrderModel struct {
		*defaultTPayoutOrderModel
	}
)

// NewTPayoutOrderModel 创建带行缓存与原子 CAS 方法的代付主订单 Model。
func NewTPayoutOrderModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutOrderModel {
	return &customTPayoutOrderModel{
		defaultTPayoutOrderModel: newTPayoutOrderModel(conn, c, opts...),
	}
}

func (m *customTPayoutOrderModel) cacheKeys(order *TPayoutOrder) []string {
	return []string{
		fmt.Sprintf("%s%v", cacheTPayoutOrderIdPrefix, order.Id),
		fmt.Sprintf("%s%v", cacheTPayoutOrderOrderNoPrefix, order.OrderNo),
		fmt.Sprintf("%s%v:%v", cacheTPayoutOrderMerchantIdMerchantOrderNoPrefix, order.MerchantId, order.MerchantOrderNo),
	}
}

// UpdateStatusCAS 仅当数据库当前 status == expectedStatus 时推进代付订单状态、成功/失败金额、回执与错误码。
func (m *customTPayoutOrderModel) UpdateStatusCAS(ctx context.Context, order *TPayoutOrder, expectedStatus int64) (bool, error) {
	query := fmt.Sprintf(
		"UPDATE %s SET `status`=?, `channel_order_no`=?, `success_amount`=?, `failed_amount`=?, `refunded_amount`=?, `pending_refund_amount`=?, `partial_refund_mode`=?, `partial_refund_status`=?, `ledger_journal_no`=?, `is_unclaimed`=?, `draw_token`=?, `draw_url`=?, `std_error_code`=?, `raw_error_code`=?, `fail_reason`=?, `completed_at`=? WHERE `id`=? AND `status`=?",
		m.table,
	)
	res, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, query,
			order.Status,
			order.ChannelOrderNo,
			order.SuccessAmount,
			order.FailedAmount,
			order.RefundedAmount,
			order.PendingRefundAmount,
			order.PartialRefundMode,
			order.PartialRefundStatus,
			order.LedgerJournalNo,
			order.IsUnclaimed,
			order.DrawToken,
			order.DrawUrl,
			order.StdErrorCode,
			order.RawErrorCode,
			order.FailReason,
			order.CompletedAt,
			order.Id,
			expectedStatus,
		)
	}, m.cacheKeys(order)...)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}

// RecordPartialRefundCAS 在 status=5（部分成功）且 pending_refund_amount >= refundDelta 时原子推进已退金额。
func (m *customTPayoutOrderModel) RecordPartialRefundCAS(ctx context.Context, order *TPayoutOrder, refundDelta decimal.Decimal, finalRefundStatus int64) (bool, error) {
	query := fmt.Sprintf(
		"UPDATE %s SET `refunded_amount` = `refunded_amount` + ?, `pending_refund_amount` = `pending_refund_amount` - ?, `partial_refund_status` = ? WHERE `id` = ? AND `status` = 5 AND `pending_refund_amount` >= ?",
		m.table,
	)
	res, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, query, refundDelta, refundDelta, finalRefundStatus, order.Id, refundDelta)
	}, m.cacheKeys(order)...)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}
