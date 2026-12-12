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

var _ TPayoutOrderModel = (*customTPayoutOrderModel)(nil)

type (
	// TPayoutOrderModel 扩展代付主订单表的原子状态机 CAS、用户身份字段读写与部分成功退回防超退更新方法。
	TPayoutOrderModel interface {
		tPayoutOrderModel
		FindOneByOrderNoFresh(ctx context.Context, orderNo string) (*TPayoutOrder, error)
		SetNotifyStatus(ctx context.Context, order *TPayoutOrder, target int32) (bool, error)
		// UpdateStatusCAS 以当前状态为乐观锁条件原子推进代付状态并同步淘汰三组行缓存，返回是否命中更新。
		UpdateStatusCAS(ctx context.Context, order *TPayoutOrder, expectedStatus int64) (bool, error)
		// RecordPartialRefundCAS 原子累加部分成功已退金额并扣减待退余额（防并发超退）且淘汰行缓存。
		RecordPartialRefundCAS(ctx context.Context, order *TPayoutOrder, refundDelta decimal.Decimal, finalRefundStatus int64) (bool, error)
		// UpdateUserIdentity 写入代付订单关联的商户用户编号（或收款账号兜底号）与平台统一用户编号并淘汰行缓存。
		UpdateUserIdentity(ctx context.Context, order *TPayoutOrder, memberID, platformUserNo string) error
		// UpdatePayeeAccountHash 写入收款账号 SHA-256 摘要供防重与风控索引，杜绝明文卡号索引。
		UpdatePayeeAccountHash(ctx context.Context, order *TPayoutOrder, accountHash string) error
		// FindUserIdentityByOrderNo 按平台代付单号查询关联的 member_id 与 platform_user_no。
		FindUserIdentityByOrderNo(ctx context.Context, orderNo string) (memberID, platformUserNo string, err error)
		// FindUserIdentityMapByOrderNos 批量按平台代付单号查询关联的 member_id 与 platform_user_no。
		FindUserIdentityMapByOrderNos(ctx context.Context, orderNos []string) (map[string][2]string, error)
		// EvictCache 淘汰代付主订单的三组行缓存（id / order_no / merchant_id+merchant_order_no）。
		EvictCache(ctx context.Context, order *TPayoutOrder) error
	}

	customTPayoutOrderModel struct {
		*defaultTPayoutOrderModel
	}

	payoutUserIdentityRow struct {
		OrderNo        string `db:"order_no"`
		MemberId       string `db:"member_id"`
		PlatformUserNo string `db:"platform_user_no"`
	}
)

// NewTPayoutOrderModel 创建带行缓存与原子 CAS 方法的代付主订单 Model。
func NewTPayoutOrderModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutOrderModel {
	return &customTPayoutOrderModel{
		defaultTPayoutOrderModel: newTPayoutOrderModel(conn, c, opts...),
	}
}

// InsertFreezeIntentTx 在发起账务冻结前持久化订单及用户标识，调用方提交后再淘汰缓存。
func InsertFreezeIntentTx(ctx context.Context, session sqlx.Session, data *TPayoutOrder, memberID, platformUserNo, accountHash string) error {
	args := []any{
		data.OrderNo, data.MerchantId, data.MerchantNo, data.BusinessType, data.AppId,
		data.MerchantOrderNo, data.BatchNo, data.ChannelOrderNo, data.OrderFrom, data.MethodCode,
		data.CountryCode, data.Currency, data.DeductMode, data.ApplyAmount, data.SuccessAmount,
		data.FailedAmount, data.RefundedAmount, data.PendingRefundAmount, data.MerchantFee, data.FeeRuleSnapshot,
		data.ActualDeductAmount, data.PayeeReceiveAmount, data.ChannelCostFee, data.AgentCommission, data.ChannelRebate,
		data.PlatformProfit, data.PayeeType, data.BankCode, data.BankName, data.BankBranch,
		data.SwiftBic, data.RoutingNo, data.PayeeAccount, data.PayeeName, data.PayeePhone,
		data.PayeeEmail, data.CertType, data.CertNo, data.Province, data.City,
		data.IsUnclaimed, data.DrawToken, data.DrawUrl, data.ClaimedAt, data.ChannelCode,
		data.AccountCode, data.ChannelProductId, data.FreezeNo, data.LedgerJournalNo, data.NotifyUrl,
		data.ClientIp, data.Status, data.PartialRefundMode, data.PartialRefundStatus, data.NotifyStatus,
		data.StdErrorCode, data.RawErrorCode, data.FailReason, data.ReceiptFileKey, data.ExtraParam,
		data.Remark, data.CompletedAt,
	}
	query := "INSERT INTO t_payout_order (" + tPayoutOrderRowsExpectAutoSet + ") VALUES (?" + strings.Repeat(",?", len(args)-1) + ")"
	res, err := session.ExecCtx(ctx, query, args...)
	if err != nil {
		return err
	}
	data.Id, err = res.LastInsertId()
	if err != nil {
		return err
	}
	_, err = session.ExecCtx(ctx, "UPDATE t_payout_order SET member_id=?, platform_user_no=?, payee_account_hash=? WHERE id=?", memberID, platformUserNo, accountHash, data.Id)
	return err
}

func (m *customTPayoutOrderModel) cacheKeys(order *TPayoutOrder) []string {
	return []string{
		fmt.Sprintf("%s%v", cacheTPayoutOrderIdPrefix, order.Id),
		fmt.Sprintf("%s%v", cacheTPayoutOrderOrderNoPrefix, order.OrderNo),
		fmt.Sprintf("%s%v:%v", cacheTPayoutOrderMerchantIdMerchantOrderNoPrefix, order.MerchantId, order.MerchantOrderNo),
	}
}

// FindOneByOrderNoFresh 绕过行缓存读取当前通道及状态，供查单、回调与撤单使用。
func (m *customTPayoutOrderModel) FindOneByOrderNoFresh(ctx context.Context, orderNo string) (*TPayoutOrder, error) {
	var row TPayoutOrder
	query := fmt.Sprintf("SELECT %s FROM %s WHERE order_no=? LIMIT 1", tPayoutOrderRows, m.table)
	if err := m.QueryRowNoCacheCtx(ctx, &row, query, orderNo); err != nil {
		return nil, err
	}
	return &row, nil
}

// UpdateStatusCAS 仅当数据库当前 status == expectedStatus 时推进代付订单状态、成功/失败金额、回执、领取时间与错误码。
func (m *customTPayoutOrderModel) UpdateStatusCAS(ctx context.Context, order *TPayoutOrder, expectedStatus int64) (bool, error) {
	query := fmt.Sprintf(
		"UPDATE %s SET `status`=?, `channel_order_no`=?, `success_amount`=?, `failed_amount`=?, `refunded_amount`=?, `pending_refund_amount`=?, `partial_refund_mode`=?, `partial_refund_status`=?, `ledger_journal_no`=?, `is_unclaimed`=?, `draw_token`=?, `draw_url`=?, `claimed_at`=?, `std_error_code`=?, `raw_error_code`=?, `fail_reason`=?, `completed_at`=? WHERE `id`=? AND `status`=?",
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
			order.ClaimedAt,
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

// UpdateUserIdentity 写入代付订单的商户用户编号与平台统一用户编号（EU 前缀）并淘汰行缓存。
func (m *customTPayoutOrderModel) UpdateUserIdentity(ctx context.Context, order *TPayoutOrder, memberID, platformUserNo string) error {
	if order == nil || order.Id == 0 {
		return nil
	}
	query := fmt.Sprintf("UPDATE %s SET `member_id` = ?, `platform_user_no` = ? WHERE `id` = ?", m.table)
	_, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, query, memberID, platformUserNo, order.Id)
	}, m.cacheKeys(order)...)
	return err
}

// UpdatePayeeAccountHash 写入收款账号 SHA-256 摘要并淘汰行缓存（PCI 零明文 PAN 索引防重）。
func (m *customTPayoutOrderModel) UpdatePayeeAccountHash(ctx context.Context, order *TPayoutOrder, accountHash string) error {
	if order == nil || order.Id == 0 || accountHash == "" {
		return nil
	}
	query := fmt.Sprintf("UPDATE %s SET `payee_account_hash` = ? WHERE `id` = ?", m.table)
	_, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, query, accountHash, order.Id)
	}, m.cacheKeys(order)...)
	return err
}

// FindUserIdentityByOrderNo 按平台代付单号查询 member_id 与 platform_user_no（旧记录返回空串）。
func (m *customTPayoutOrderModel) FindUserIdentityByOrderNo(ctx context.Context, orderNo string) (string, string, error) {
	var row payoutUserIdentityRow
	query := fmt.Sprintf("SELECT `order_no`, `member_id`, `platform_user_no` FROM %s WHERE `order_no` = ? LIMIT 1", m.table)
	err := m.QueryRowNoCacheCtx(ctx, &row, query, orderNo)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", "", nil
		}
		return "", "", err
	}
	return row.MemberId, row.PlatformUserNo, nil
}

// FindUserIdentityMapByOrderNos 批量按平台代付单号查询 [member_id, platform_user_no]，供列表分页回填使用。
func (m *customTPayoutOrderModel) FindUserIdentityMapByOrderNos(ctx context.Context, orderNos []string) (map[string][2]string, error) {
	out := make(map[string][2]string, len(orderNos))
	if len(orderNos) == 0 {
		return out, nil
	}
	holders := make([]string, len(orderNos))
	args := make([]any, len(orderNos))
	for i, no := range orderNos {
		holders[i] = "?"
		args[i] = no
	}
	query := fmt.Sprintf("SELECT `order_no`, `member_id`, `platform_user_no` FROM %s WHERE `order_no` IN (%s)", m.table, strings.Join(holders, ","))
	var rows []payoutUserIdentityRow
	if err := m.QueryRowsNoCacheCtx(ctx, &rows, query, args...); err != nil {
		return out, err
	}
	for _, r := range rows {
		out[r.OrderNo] = [2]string{r.MemberId, r.PlatformUserNo}
	}
	return out, nil
}

// EvictCache 主动淘汰代付主订单三组行缓存，供事务 SQL 更新后使用。
func (m *customTPayoutOrderModel) EvictCache(ctx context.Context, order *TPayoutOrder) error {
	if order == nil {
		return nil
	}
	return m.DelCacheCtx(ctx, m.cacheKeys(order)...)
}

// SetNotifyStatus 只修改通知状态。发送中不得覆盖终态，失败结果不得覆盖成功。
func (m *customTPayoutOrderModel) SetNotifyStatus(ctx context.Context, order *TPayoutOrder, target int32) (bool, error) {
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
