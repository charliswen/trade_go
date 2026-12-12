// Package logic 实现 ledger-rpc 的全部账务清结算核心逻辑：
// 包括六池账户管理、防死锁事务记账引擎、代收入账瀑布、代付冻结与终态结算、争议扣款与明细查询。
package logic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/dbx"
	"trade_go/pkg/idgen"
	"trade_go/pkg/outbox"
)

// accountKey 唯一标识一个资金账户（与 t_account.uk_owner_sub_currency 对应）。
type accountKey struct {
	OwnerType int64
	OwnerID   int64
	SubType   string
	Currency  string
}

// accountRow 用于在 sqlx.Session 事务内直接扫描 t_account 行，绕过 Redis 行缓存杜绝脏读。
type accountRow struct {
	ID                    int64           `db:"id"`
	AccountNo             string          `db:"account_no"`
	OwnerType             int64           `db:"owner_type"`
	OwnerID               int64           `db:"owner_id"`
	AccountSubType        string          `db:"account_sub_type"`
	Currency              string          `db:"currency"`
	AvailableBalance      decimal.Decimal `db:"available_balance"`
	PendingBalance        decimal.Decimal `db:"pending_balance"`
	FrozenBalance         decimal.Decimal `db:"frozen_balance"`
	RollingReserveBalance decimal.Decimal `db:"rolling_reserve_balance"`
	FixedReserveBalance   decimal.Decimal `db:"fixed_reserve_balance"`
	AdvanceBalance        decimal.Decimal `db:"advance_balance"`
	Status                int64           `db:"status"`
}

func (r accountRow) toState() kernel.AccountState {
	return kernel.AccountState{
		ID:                    r.ID,
		AccountNo:             r.AccountNo,
		OwnerType:             r.OwnerType,
		OwnerID:               r.OwnerID,
		AccountSubType:        r.AccountSubType,
		Currency:              r.Currency,
		Status:                r.Status,
		AvailableBalance:      r.AvailableBalance,
		PendingBalance:        r.PendingBalance,
		FrozenBalance:         r.FrozenBalance,
		RollingReserveBalance: r.RollingReserveBalance,
		FixedReserveBalance:   r.FixedReserveBalance,
		AdvanceBalance:        r.AdvanceBalance,
	}
}

func (r accountRow) toPB() *pb.AccountInfo {
	return &pb.AccountInfo{
		Id:                    uint64(r.ID),
		AccountNo:             r.AccountNo,
		OwnerType:             int32(r.OwnerType),
		OwnerId:               uint64(r.OwnerID),
		AccountSubType:        r.AccountSubType,
		Currency:              r.Currency,
		AvailableBalance:      r.AvailableBalance.StringFixed(6),
		PendingBalance:        r.PendingBalance.StringFixed(6),
		FrozenBalance:         r.FrozenBalance.StringFixed(6),
		RollingReserveBalance: r.RollingReserveBalance.StringFixed(6),
		FixedReserveBalance:   r.FixedReserveBalance.StringFixed(6),
		AdvanceBalance:        r.AdvanceBalance.StringFixed(6),
		Status:                int32(r.Status),
	}
}

func toAccountInfoFromModel(a *model.TAccount) *pb.AccountInfo {
	if a == nil {
		return nil
	}
	accInfo := &pb.AccountInfo{
		Id:                    uint64(a.Id),
		AccountNo:             a.AccountNo,
		OwnerType:             int32(a.OwnerType),
		OwnerId:               uint64(a.OwnerId),
		AccountSubType:        a.AccountSubType,
		Currency:              a.Currency,
		AvailableBalance:      a.AvailableBalance.StringFixed(6),
		PendingBalance:        a.PendingBalance.StringFixed(6),
		FrozenBalance:         a.FrozenBalance.StringFixed(6),
		RollingReserveBalance: a.RollingReserveBalance.StringFixed(6),
		FixedReserveBalance:   a.FixedReserveBalance.StringFixed(6),
		AdvanceBalance:        a.AdvanceBalance.StringFixed(6),
		Status:                int32(a.Status),
	}
	if !a.CreatedAt.IsZero() {
		accInfo.CreatedAt = a.CreatedAt.UTC().Format(time.RFC3339)
	}
	if !a.UpdatedAt.IsZero() {
		accInfo.UpdatedAt = a.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return accInfo
}

// ensureAndLockAccountsTx 在同一事务内幂等确保所有目标账户存在，并强制按 id ASC 升序执行 SELECT ... FOR UPDATE，
// 从根源上消除跨账户（商户户 + 平台清算/手续费/垫资户）并发记账死锁。
func ensureAndLockAccountsTx(ctx context.Context, session sqlx.Session, keys []accountKey) (map[accountKey]kernel.AccountState, error) {
	seen := make(map[accountKey]struct{}, len(keys))
	unique := make([]accountKey, 0, len(keys))
	for _, k := range keys {
		k.Currency = strings.ToUpper(strings.TrimSpace(k.Currency))
		if k.SubType == "" {
			k.SubType = kernel.SubTypeMain
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		unique = append(unique, k)
	}

	ids := make([]int64, 0, len(unique))
	for _, k := range unique {
		accNo := fmt.Sprintf("ACC%d_%d_%s_%s", k.OwnerType, k.OwnerID, k.SubType, k.Currency)
		if _, err := session.ExecCtx(ctx,
			`INSERT IGNORE INTO t_account (account_no, owner_type, owner_id, account_sub_type, currency, status)
			 VALUES (?, ?, ?, ?, ?, 1)`,
			accNo, k.OwnerType, k.OwnerID, k.SubType, k.Currency,
		); err != nil {
			return nil, fmt.Errorf("ensure account %s: %w", accNo, err)
		}
		var id int64
		if err := session.QueryRowCtx(ctx, &id,
			`SELECT id FROM t_account WHERE owner_type = ? AND owner_id = ? AND account_sub_type = ? AND currency = ?`,
			k.OwnerType, k.OwnerID, k.SubType, k.Currency,
		); err != nil {
			return nil, fmt.Errorf("lookup account id %s: %w", accNo, err)
		}
		ids = append(ids, id)
	}

	// 严格按账户主键 id 升序加行锁（防死锁铁律）
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	placeholders := strings.TrimRight(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	lockSQL := fmt.Sprintf(
		`SELECT id, account_no, owner_type, owner_id, account_sub_type, currency,
		        available_balance, pending_balance, frozen_balance,
		        rolling_reserve_balance, fixed_reserve_balance, advance_balance, status
		   FROM t_account
		  WHERE id IN (%s)
		  ORDER BY id ASC
		    FOR UPDATE`, placeholders)

	var rows []accountRow
	if err := session.QueryRowsCtx(ctx, &rows, lockSQL, args...); err != nil {
		return nil, fmt.Errorf("lock accounts: %w", err)
	}
	result := make(map[accountKey]kernel.AccountState, len(rows))
	for _, r := range rows {
		st := r.toState()
		result[accountKey{
			OwnerType: st.OwnerType,
			OwnerID:   st.OwnerID,
			SubType:   st.AccountSubType,
			Currency:  st.Currency,
		}] = st
	}
	return result, nil
}

// loadPolicyTx 读取账户的结算、保证金与预支策略；若未配置则返回默认 T+0 策略。
func loadPolicyTx(ctx context.Context, session sqlx.Session, accountID int64) (kernel.PolicySnapshot, error) {
	var row struct {
		SettleCycleType       int64           `db:"settle_cycle_type"`
		SettleDays            uint32          `db:"settle_days"`
		RollingReserveEnabled int64           `db:"rolling_reserve_enabled"`
		RollingReserveRate    decimal.Decimal `db:"rolling_reserve_rate"`
		RollingReserveDays    uint32          `db:"rolling_reserve_days"`
		RollingReserveCap     decimal.Decimal `db:"rolling_reserve_cap"`
		FixedReserveTarget    decimal.Decimal `db:"fixed_reserve_target"`
		FixedReserveAutoFill  int64           `db:"fixed_reserve_auto_fill"`
		AdvanceEnabled        int64           `db:"advance_enabled"`
		AdvanceLimit          decimal.Decimal `db:"advance_limit"`
		AdvanceAutoRepay      int64           `db:"advance_auto_repay"`
		WarnBalance           decimal.Decimal `db:"warn_balance"`
		WithdrawFeeType       int64           `db:"withdraw_fee_type"`
		WithdrawFeeRate       decimal.Decimal `db:"withdraw_fee_rate"`
		WithdrawFeeFixed      decimal.Decimal `db:"withdraw_fee_fixed"`
		WithdrawFxMarkup      decimal.Decimal `db:"withdraw_fx_markup"`
	}
	err := session.QueryRowCtx(ctx, &row,
		`SELECT settle_cycle_type, settle_days, rolling_reserve_enabled, rolling_reserve_rate,
		        rolling_reserve_days, rolling_reserve_cap, fixed_reserve_target,
		        fixed_reserve_auto_fill, advance_enabled, advance_limit, advance_auto_repay, warn_balance,
		        withdraw_fee_type, withdraw_fee_rate, withdraw_fee_fixed, withdraw_fx_markup
		   FROM t_account_policy
		  WHERE account_id = ?`, accountID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
			return kernel.DefaultPolicy(), nil
		}
		return kernel.PolicySnapshot{}, fmt.Errorf("load account policy: %w", err)
	}
	return kernel.PolicySnapshot{
		SettleCycleType:       row.SettleCycleType,
		SettleDays:            row.SettleDays,
		RollingReserveEnabled: row.RollingReserveEnabled == 1,
		RollingReserveRate:    row.RollingReserveRate,
		RollingReserveDays:    row.RollingReserveDays,
		RollingReserveCap:     row.RollingReserveCap,
		FixedReserveTarget:    row.FixedReserveTarget,
		FixedReserveAutoFill:  row.FixedReserveAutoFill == 1,
		AdvanceEnabled:        row.AdvanceEnabled == 1,
		AdvanceLimit:          row.AdvanceLimit,
		AdvanceAutoRepay:      row.AdvanceAutoRepay == 1,
		WarnBalance:           row.WarnBalance,
		WithdrawFeeType:       row.WithdrawFeeType,
		WithdrawFeeRate:       row.WithdrawFeeRate,
		WithdrawFeeFixed:      row.WithdrawFeeFixed,
		WithdrawFxMarkup:      row.WithdrawFxMarkup,
	}, nil
}

// insertJournalIdempotentTx 尝试插入全局幂等记账凭证（uk_biz_idempotent: biz_type, biz_no, sub_seq）。
// 若命中 MySQL 1062 重复键，则回查原已记账凭证号并返回 duplicate=true，实现强幂等重放。
func insertJournalIdempotentTx(
	ctx context.Context,
	session sqlx.Session,
	gen *idgen.Generator,
	bizType, bizNo string,
	subSeq uint32,
	merchantID uint64,
	currency string,
	totalAmount decimal.Decimal,
	remark string,
) (journalNo string, duplicate bool, err error) {
	journalNo = gen.Next(idgen.PrefixLedgerJournal)
	_, err = session.ExecCtx(ctx,
		`INSERT INTO t_ledger_journal
			(journal_no, biz_type, biz_no, sub_seq, merchant_id, currency, total_amount, status, operator_type, operator_id, remark, posted_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 1, 1, 0, ?, ?)`,
		journalNo, bizType, bizNo, subSeq, merchantID, currency, totalAmount.StringFixed(6), remark, time.Now().UTC(),
	)
	if err != nil {
		if isMySQLDuplicateErr(err) {
			var existing string
			qErr := session.QueryRowCtx(ctx, &existing,
				`SELECT journal_no FROM t_ledger_journal WHERE biz_type = ? AND biz_no = ? AND sub_seq = ?`,
				bizType, bizNo, subSeq,
			)
			if qErr != nil {
				return "", false, fmt.Errorf("lookup existing journal: %w", qErr)
			}
			return existing, true, nil
		}
		return "", false, fmt.Errorf("insert ledger journal: %w", err)
	}
	return journalNo, false, nil
}

// applyAccountDeltasAndEntriesTx 按账户 ID 升序执行带非负条件保护的余额 UPDATE，并逐条写入 t_ledger_entry 复式分录。
func applyAccountDeltasAndEntriesTx(
	ctx context.Context,
	session sqlx.Session,
	gen *idgen.Generator,
	journalNo string,
	deltas map[int64]*kernel.AccountDelta,
	entries []kernel.EntryLeg,
) error {
	ids := make([]int64, 0, len(deltas))
	for id := range deltas {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	for _, id := range ids {
		d := deltas[id]
		if d.AvailableDelta.IsZero() && d.PendingDelta.IsZero() && d.FrozenDelta.IsZero() &&
			d.RollingReserveDelta.IsZero() && d.FixedReserveDelta.IsZero() && d.AdvanceDelta.IsZero() {
			continue
		}

		whereClauses := []string{"id = ?"}
		args := []any{
			d.AvailableDelta.StringFixed(6),
			d.PendingDelta.StringFixed(6),
			d.FrozenDelta.StringFixed(6),
			d.RollingReserveDelta.StringFixed(6),
			d.FixedReserveDelta.StringFixed(6),
			d.AdvanceDelta.StringFixed(6),
			id,
		}

		// 非平台账户在任意池扣减时强制追加 WHERE <pool> >= ? 防并发超扣
		if d.OwnerType != kernel.OwnerPlatform {
			if d.AvailableDelta.IsNegative() {
				whereClauses = append(whereClauses, "available_balance >= ?")
				args = append(args, d.AvailableDelta.Abs().StringFixed(6))
			}
			if d.PendingDelta.IsNegative() {
				whereClauses = append(whereClauses, "pending_balance >= ?")
				args = append(args, d.PendingDelta.Abs().StringFixed(6))
			}
			if d.FrozenDelta.IsNegative() {
				whereClauses = append(whereClauses, "frozen_balance >= ?")
				args = append(args, d.FrozenDelta.Abs().StringFixed(6))
			}
			if d.RollingReserveDelta.IsNegative() {
				whereClauses = append(whereClauses, "rolling_reserve_balance >= ?")
				args = append(args, d.RollingReserveDelta.Abs().StringFixed(6))
			}
			if d.FixedReserveDelta.IsNegative() {
				whereClauses = append(whereClauses, "fixed_reserve_balance >= ?")
				args = append(args, d.FixedReserveDelta.Abs().StringFixed(6))
			}
			if d.AdvanceDelta.IsNegative() {
				whereClauses = append(whereClauses, "advance_balance >= ?")
				args = append(args, d.AdvanceDelta.Abs().StringFixed(6))
			}
		}

		updateSQL := fmt.Sprintf(
			`UPDATE t_account
			    SET available_balance       = available_balance + ?,
			        pending_balance         = pending_balance + ?,
			        frozen_balance          = frozen_balance + ?,
			        rolling_reserve_balance = rolling_reserve_balance + ?,
			        fixed_reserve_balance   = fixed_reserve_balance + ?,
			        advance_balance         = advance_balance + ?,
			        version                 = version + 1
			  WHERE %s`, strings.Join(whereClauses, " AND "))

		res, err := session.ExecCtx(ctx, updateSQL, args...)
		if err != nil {
			return fmt.Errorf("update account %d balance: %w", id, err)
		}
		if err := dbx.RequireRowsAffected(res, 1, kernel.ErrInsufficientBalance); err != nil {
			return err
		}
	}

	const entrySQL = `INSERT INTO t_ledger_entry
		(entry_no, journal_no, account_id, owner_type, owner_id, currency, pool_type, direction, biz_type, biz_no, amount, balance_before, balance_after, remark)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	for _, e := range entries {
		entryNo := gen.Next("LE")
		if _, err := session.ExecCtx(ctx, entrySQL,
			entryNo, journalNo, e.AccountID, e.OwnerType, e.OwnerID, e.Currency,
			e.PoolType, e.Direction, e.BizType, e.BizNo,
			e.Amount.StringFixed(6), e.BalanceBefore.StringFixed(6), e.BalanceAfter.StringFixed(6),
			e.Remark,
		); err != nil {
			return fmt.Errorf("insert ledger entry %s: %w", entryNo, err)
		}
	}
	return nil
}

// maybeEmitLowBalanceOutboxTx 若账户配置了余额低水位阈值且变动后可用余额低于阈值，则同事务写入预警 Outbox 事件。
func maybeEmitLowBalanceOutboxTx(ctx context.Context, session sqlx.Session, gen *idgen.Generator, acc kernel.AccountState, policy kernel.PolicySnapshot, refNo string) error {
	if policy.WarnBalance.LessThanOrEqual(decimal.Zero) || acc.AvailableBalance.GreaterThanOrEqual(policy.WarnBalance) {
		return nil
	}
	eventID := gen.Next("EV")
	return outbox.InsertSessionTx(ctx, session, eventID, "trade.ledger.balance_low", acc.AccountNo, map[string]any{
		"account_id":        acc.ID,
		"account_no":        acc.AccountNo,
		"owner_type":        acc.OwnerType,
		"owner_id":          acc.OwnerID,
		"currency":          acc.Currency,
		"available_balance": acc.AvailableBalance.StringFixed(6),
		"warn_balance":      policy.WarnBalance.StringFixed(6),
		"biz_ref_no":        refNo,
	})
}

// isMySQLDuplicateErr 判断是否为 MySQL 1062 唯一键冲突错误（用于强幂等识别）。
func isMySQLDuplicateErr(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}

// mapKernelErr 将账务内核领域错误映射为语义准确的 gRPC Status 错误码（若已是 gRPC Status 则原样保留）。
func mapKernelErr(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	switch {
	case errors.Is(err, kernel.ErrInvalidAmount),
		errors.Is(err, kernel.ErrInvalidOutcome),
		errors.Is(err, kernel.ErrUnknownOutcomeDeny),
		errors.Is(err, kernel.ErrInvalidPoolType),
		errors.Is(err, kernel.ErrInvalidDirection),
		errors.Is(err, kernel.ErrSameAccountTransfer),
		errors.Is(err, kernel.ErrCurrencyMismatch),
		errors.Is(err, kernel.ErrInvalidHoliday),
		errors.Is(err, kernel.ErrInvalidCommissionRule),
		errors.Is(err, kernel.ErrInvalidCommissionPlan):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, kernel.ErrInsufficientBalance),
		errors.Is(err, kernel.ErrInsufficientFrozen),
		errors.Is(err, kernel.ErrAccountRestricted),
		errors.Is(err, kernel.ErrSelfApprovalDeny),
		errors.Is(err, kernel.ErrAdvanceDisabled),
		errors.Is(err, kernel.ErrAdvanceLimitExceed),
		errors.Is(err, kernel.ErrNonManualFreezeDeny),
		errors.Is(err, kernel.ErrSubLedgerPoolAdjustDeny),
		errors.Is(err, kernel.ErrAccountHasBalance):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		return status.Errorf(codes.Internal, "ledger error: %v", err)
	}
}

// loadWaterfallSnapshotsTx 在当前事务内按 created_at ASC 锁行读取指定账户的待补扣队列与未结清预支台账。
func loadWaterfallSnapshotsTx(ctx context.Context, session sqlx.Session, accountID int64) ([]kernel.PendingDeductSnapshot, []kernel.AdvanceSnapshot, error) {
	var deductRows []struct {
		ID           int64           `db:"id"`
		DeductNo     string          `db:"deduct_no"`
		SourceType   int64           `db:"source_type"`
		RemainAmount decimal.Decimal `db:"remain_amount"`
	}
	if err := session.QueryRowsCtx(ctx, &deductRows,
		`SELECT id, deduct_no, source_type, remain_amount
		   FROM t_ledger_pending_deduct
		  WHERE account_id = ? AND status IN (1, 3) AND remain_amount > 0
		  ORDER BY created_at ASC, id ASC
		    FOR UPDATE`, accountID,
	); err != nil {
		return nil, nil, err
	}
	pendingDeducts := make([]kernel.PendingDeductSnapshot, 0, len(deductRows))
	for _, r := range deductRows {
		pendingDeducts = append(pendingDeducts, kernel.PendingDeductSnapshot{
			ID: r.ID, DeductNo: r.DeductNo, SourceType: r.SourceType, RemainAmount: r.RemainAmount,
		})
	}

	var advRows []struct {
		ID           int64           `db:"id"`
		AdvanceNo    string          `db:"advance_no"`
		RemainAmount decimal.Decimal `db:"remain_amount"`
	}
	if err := session.QueryRowsCtx(ctx, &advRows,
		`SELECT id, advance_no, remain_amount
		   FROM t_ledger_advance_record
		  WHERE account_id = ? AND status IN (1, 2) AND remain_amount > 0
		  ORDER BY created_at ASC, id ASC
		    FOR UPDATE`, accountID,
	); err != nil {
		return nil, nil, err
	}
	openAdvances := make([]kernel.AdvanceSnapshot, 0, len(advRows))
	for _, r := range advRows {
		openAdvances = append(openAdvances, kernel.AdvanceSnapshot{
			ID: r.ID, AdvanceNo: r.AdvanceNo, RemainAmount: r.RemainAmount,
		})
	}
	return pendingDeducts, openAdvances, nil
}

// applyWaterfallSubLedgersTx 将三级自动抵扣瀑布产生的待补扣核销、预支归还与定额保证金补足台账写入数据库。
func applyWaterfallSubLedgersTx(
	ctx context.Context,
	session sqlx.Session,
	gen *idgen.Generator,
	now time.Time,
	journalNo, bizNo string,
	merchantAcc kernel.AccountState,
	pendingApplies []kernel.PendingDeductApply,
	advanceApplies []kernel.AdvanceRepayApply,
	fixedReserveFilled decimal.Decimal,
	fixedReserveRemark string,
) error {
	if fixedReserveFilled.GreaterThan(decimal.Zero) {
		resNo := gen.Next("FR")
		if _, err := session.ExecCtx(ctx,
			`INSERT INTO t_ledger_reserve_record
				(reserve_no, account_id, merchant_id, currency, reserve_type, source_type, biz_no, amount, released_amount, deducted_amount, remain_amount, release_at, status, hold_journal_no, operator_id, remark)
			 VALUES (?, ?, ?, ?, 2, 4, ?, ?, 0, 0, ?, NULL, 1, ?, 0, ?)`,
			resNo, merchantAcc.ID, merchantAcc.OwnerID, merchantAcc.Currency, bizNo,
			fixedReserveFilled.StringFixed(6), fixedReserveFilled.StringFixed(6), journalNo, fixedReserveRemark,
		); err != nil {
			return err
		}
	}

	for _, d := range pendingApplies {
		st := 3 // 3: 部分已扣
		var doneAt sql.NullTime
		if d.FullyCompleted {
			st = 4 // 4: 已全部扣款
			doneAt = sql.NullTime{Time: now, Valid: true}
		}
		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_pending_deduct
			    SET deducted_amount = deducted_amount + ?,
			        remain_amount   = ?,
			        status          = ?,
			        last_journal_no = ?,
			        deducted_at     = COALESCE(?, deducted_at)
			  WHERE id = ?`,
			d.AppliedAmount.StringFixed(6), d.NewRemain.StringFixed(6), st, journalNo, doneAt, d.ID,
		); err != nil {
			return err
		}
	}

	for _, a := range advanceApplies {
		st := 2 // 2: 部分归还
		var doneAt sql.NullTime
		if a.FullyCompleted {
			st = 3 // 3: 已结清
			doneAt = sql.NullTime{Time: now, Valid: true}
		}
		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_advance_record
			    SET repaid_amount = repaid_amount + ?,
			        remain_amount = ?,
			        status        = ?,
			        repaid_at     = COALESCE(?, repaid_at)
			  WHERE id = ?`,
			a.RepaidAmount.StringFixed(6), a.NewRemain.StringFixed(6), st, doneAt, a.ID,
		); err != nil {
			return err
		}
	}
	return nil
}

// currencyDefaultCountry 将常见结算币种映射到对应的默认国家节假日日历（同时叠加通用国际日历 ''）。
func currencyDefaultCountry(currency string) string {
	switch strings.ToUpper(strings.TrimSpace(currency)) {
	case "USD":
		return "US"
	case "BRL":
		return "BR"
	case "GBP":
		return "GB"
	case "EUR":
		return "DE"
	case "MXN":
		return "MX"
	case "CAD":
		return "CA"
	case "AUD":
		return "AU"
	case "PHP":
		return "PH"
	case "INR":
		return "IN"
	case "SGD":
		return "SG"
	case "MYR":
		return "MY"
	case "IDR":
		return "ID"
	case "THB":
		return "TH"
	case "VND":
		return "VN"
	case "JPY":
		return "JP"
	case "HKD":
		return "HK"
	default:
		return ""
	}
}

// loadHolidayOverridesTx 加载指定时间窗口内适用于 T+N 工作日计算的节假日与调休覆盖表（国家专属配置优先于通用国际配置）。
func loadHolidayOverridesTx(ctx context.Context, session sqlx.Session, countryCode string, from, to time.Time) (map[string]int64, error) {
	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	startDate := from.UTC().Format("2006-01-02")
	endDate := to.UTC().Format("2006-01-02")

	var rows []struct {
		CountryCode  string    `db:"country_code"`
		CalendarDate time.Time `db:"calendar_date"`
		DayType      int64     `db:"day_type"`
	}
	var err error
	if cc != "" {
		err = session.QueryRowsCtx(ctx, &rows,
			`SELECT country_code, calendar_date, day_type
			   FROM t_holiday_calendar
			  WHERE country_code IN ('', ?) AND calendar_date >= ? AND calendar_date <= ?`,
			cc, startDate, endDate,
		)
	} else {
		err = session.QueryRowsCtx(ctx, &rows,
			`SELECT country_code, calendar_date, day_type
			   FROM t_holiday_calendar
			  WHERE country_code = '' AND calendar_date >= ? AND calendar_date <= ?`,
			startDate, endDate,
		)
	}
	if err != nil {
		return nil, err
	}
	overrides := make(map[string]int64, len(rows))
	// 先写入通用国际日历，再由国家专属日历覆盖
	for _, r := range rows {
		if r.CountryCode == "" {
			overrides[r.CalendarDate.UTC().Format("2006-01-02")] = r.DayType
		}
	}
	for _, r := range rows {
		if r.CountryCode != "" {
			overrides[r.CalendarDate.UTC().Format("2006-01-02")] = r.DayType
		}
	}
	return overrides, nil
}
