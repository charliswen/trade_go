package model

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinOrderModel = (*customTPayinOrderModel)(nil)

type (
	// TPayinOrderModel 扩展代收订单表的自定义原子状态机 CAS 与防超退更新方法。
	TPayinOrderModel interface {
		tPayinOrderModel
		// UpdateStatusCAS 以当前状态为乐观锁条件原子推进订单状态并同步淘汰三组行缓存，返回是否命中更新。
		UpdateStatusCAS(ctx context.Context, order *TPayinOrder, expectedStatus int64) (bool, error)
		// IncrementRefundedAmountCAS 原子累加已退款金额（严格校验 refunded_amount + delta <= actual_paid_amount 防并发超退）并淘汰行缓存。
		IncrementRefundedAmountCAS(ctx context.Context, order *TPayinOrder, delta decimal.Decimal) (bool, error)
		// IncrementDisputedAmountCAS 原子累加正式拒付金额并淘汰行缓存。
		IncrementDisputedAmountCAS(ctx context.Context, order *TPayinOrder, delta decimal.Decimal) (bool, error)
	}

	customTPayinOrderModel struct {
		*defaultTPayinOrderModel
	}
)

// NewTPayinOrderModel 创建带行缓存与原子 CAS 方法的代收订单 Model。
func NewTPayinOrderModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinOrderModel {
	return &customTPayinOrderModel{
		defaultTPayinOrderModel: newTPayinOrderModel(conn, c, opts...),
	}
}

func (m *customTPayinOrderModel) cacheKeys(order *TPayinOrder) []string {
	return []string{
		fmt.Sprintf("%s%v", cacheTPayinOrderIdPrefix, order.Id),
		fmt.Sprintf("%s%v", cacheTPayinOrderOrderNoPrefix, order.OrderNo),
		fmt.Sprintf("%s%v:%v", cacheTPayinOrderMerchantIdMerchantOrderNoPrefix, order.MerchantId, order.MerchantOrderNo),
	}
}

// UpdateStatusCAS 仅当数据库当前 status == expectedStatus 时更新订单状态、实付金额、渠道单号、错误码与支付时间。
func (m *customTPayinOrderModel) UpdateStatusCAS(ctx context.Context, order *TPayinOrder, expectedStatus int64) (bool, error) {
	query := fmt.Sprintf(
		"UPDATE %s SET `status`=?, `channel_order_no`=?, `actual_paid_amount`=?, `merchant_fee`=?, `settle_amount`=?, `platform_profit`=?, `paid_at`=?, `std_error_code`=?, `raw_error_code`=?, `fail_reason`=? WHERE `id`=? AND `status`=?",
		m.table,
	)
	res, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, query,
			order.Status,
			order.ChannelOrderNo,
			order.ActualPaidAmount,
			order.MerchantFee,
			order.SettleAmount,
			order.PlatformProfit,
			order.PaidAt,
			order.StdErrorCode,
			order.RawErrorCode,
			order.FailReason,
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

// IncrementRefundedAmountCAS 原子累加已成功退款金额并利用 SQL 行条件防止并发超退。
func (m *customTPayinOrderModel) IncrementRefundedAmountCAS(ctx context.Context, order *TPayinOrder, delta decimal.Decimal) (bool, error) {
	query := fmt.Sprintf(
		"UPDATE %s SET `refunded_amount` = `refunded_amount` + ?, `ledger_status` = 2 WHERE `id` = ? AND `status` = 4 AND (`refunded_amount` + ?) <= IF(`actual_paid_amount` > 0, `actual_paid_amount`, `amount`)",
		m.table,
	)
	res, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, query, delta, order.Id, delta)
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

// IncrementDisputedAmountCAS 原子累加正式拒付金额并淘汰三组行缓存。
func (m *customTPayinOrderModel) IncrementDisputedAmountCAS(ctx context.Context, order *TPayinOrder, delta decimal.Decimal) (bool, error) {
	query := fmt.Sprintf(
		"UPDATE %s SET `disputed_amount` = `disputed_amount` + ?, `ledger_status` = 2 WHERE `id` = ?",
		m.table,
	)
	res, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, query, delta, order.Id)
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
