package model

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinOrderModel = (*customTPayinOrderModel)(nil)

type (
	// TPayinOrderModel 扩展代收订单表的自定义原子状态机 CAS 与防超退更新方法。
	TPayinOrderModel interface {
		tPayinOrderModel
		SetNotifyStatus(ctx context.Context, order *TPayinOrder, target int32) (bool, error)
		// UpdateStatusCAS 以当前状态为乐观锁条件原子推进订单状态并同步淘汰三组行缓存，返回是否命中更新。
		UpdateStatusCAS(ctx context.Context, order *TPayinOrder, expectedStatus int64) (bool, error)
		// IncrementRefundedAmountCAS 原子累加已退款金额（严格校验 refunded_amount + delta <= actual_paid_amount 防并发超退）并淘汰行缓存。
		IncrementRefundedAmountCAS(ctx context.Context, order *TPayinOrder, delta decimal.Decimal) (bool, error)
		// IncrementDisputedAmountCAS 原子累加正式拒付金额并淘汰行缓存。
		IncrementDisputedAmountCAS(ctx context.Context, order *TPayinOrder, delta decimal.Decimal) (bool, error)
		// UpdatePlatformUserNo 写入代收单关联的平台统一用户编号（platform_user_no）并同步淘汰行缓存。
		UpdatePlatformUserNo(ctx context.Context, order *TPayinOrder, platformUserNo string) error
		// FindPlatformUserNoByOrderNo 按平台代收单号查询对应的平台统一用户编号。
		FindPlatformUserNoByOrderNo(ctx context.Context, orderNo string) (string, error)
		// FindPlatformUserNoMapByOrderNos 批量按平台代收单号查询对应的平台统一用户编号。
		FindPlatformUserNoMapByOrderNos(ctx context.Context, orderNos []string) (map[string]string, error)
	}

	customTPayinOrderModel struct {
		*defaultTPayinOrderModel
	}

	payinPlatformUserRow struct {
		OrderNo        string `db:"order_no"`
		PlatformUserNo string `db:"platform_user_no"`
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

// UpdatePlatformUserNo 更新代收订单表上的平台统一用户编号（EU 前缀）并淘汰行缓存。
func (m *customTPayinOrderModel) UpdatePlatformUserNo(ctx context.Context, order *TPayinOrder, platformUserNo string) error {
	if order == nil || order.Id == 0 || platformUserNo == "" {
		return nil
	}
	query := fmt.Sprintf("UPDATE %s SET `platform_user_no` = ? WHERE `id` = ?", m.table)
	_, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, query, platformUserNo, order.Id)
	}, m.cacheKeys(order)...)
	return err
}

// FindPlatformUserNoByOrderNo 按平台代收单号读取平台统一用户编号（旧数据为空串）。
func (m *customTPayinOrderModel) FindPlatformUserNoByOrderNo(ctx context.Context, orderNo string) (string, error) {
	var platformUserNo string
	query := fmt.Sprintf("SELECT `platform_user_no` FROM %s WHERE `order_no` = ? LIMIT 1", m.table)
	err := m.QueryRowNoCacheCtx(ctx, &platformUserNo, query, orderNo)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", err
	}
	return platformUserNo, nil
}

// FindPlatformUserNoMapByOrderNos 批量按平台代收单号查询 platform_user_no 映射，供列表分页回填使用。
func (m *customTPayinOrderModel) FindPlatformUserNoMapByOrderNos(ctx context.Context, orderNos []string) (map[string]string, error) {
	out := make(map[string]string, len(orderNos))
	if len(orderNos) == 0 {
		return out, nil
	}
	holders := make([]string, len(orderNos))
	args := make([]any, len(orderNos))
	for i, no := range orderNos {
		holders[i] = "?"
		args[i] = no
	}
	query := fmt.Sprintf("SELECT `order_no`, `platform_user_no` FROM %s WHERE `order_no` IN (%s)", m.table, strings.Join(holders, ","))
	var rows []payinPlatformUserRow
	if err := m.QueryRowsNoCacheCtx(ctx, &rows, query, args...); err != nil {
		return out, err
	}
	for _, r := range rows {
		out[r.OrderNo] = r.PlatformUserNo
	}
	return out, nil
}

// SetNotifyStatus 只修改通知状态。发送中不得覆盖终态，失败结果不得覆盖成功。
func (m *customTPayinOrderModel) SetNotifyStatus(ctx context.Context, order *TPayinOrder, target int32) (bool, error) {
	query := fmt.Sprintf("UPDATE %s SET notify_status=? WHERE id=? AND notify_status<>? AND notify_status<>2 AND (?<>1 OR notify_status=0)", m.table)
	res, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, query, target, order.Id, target, target)
	}, m.cacheKeys(order)...)
	if err != nil {
		return false, err
	}
	changed, err := res.RowsAffected()
	return changed == 1, err
}
