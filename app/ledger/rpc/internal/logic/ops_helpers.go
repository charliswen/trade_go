package logic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/dbx"
	"trade_go/pkg/idgen"
	"trade_go/pkg/money"
)

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func formatNullTime(nt sql.NullTime) string {
	if !nt.Valid || nt.Time.IsZero() {
		return ""
	}
	return nt.Time.UTC().Format(time.RFC3339)
}

func nullableString(ns sql.NullString) string {
	if ns.Valid {
		return ns.String
	}
	return ""
}

func boolToInt64(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func nullStr(s string) sql.NullString {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: trimmed, Valid: true}
}

func parsePositiveDecimal(raw, field string) (decimal.Decimal, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return decimal.Zero, status.Errorf(codes.InvalidArgument, "%s is required", field)
	}
	d, err := money.Parse(trimmed)
	if err != nil {
		return decimal.Zero, status.Errorf(codes.InvalidArgument, "invalid %s %q: %v", field, raw, err)
	}
	d = money.RoundAmount(d)
	if !d.IsPositive() {
		return decimal.Zero, status.Errorf(codes.InvalidArgument, "%s must be positive", field)
	}
	return d, nil
}

func parseOptionalNonNegDecimal(raw, field string, scale int32) (decimal.Decimal, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return decimal.Zero, false, nil
	}
	d, err := money.Parse(trimmed)
	if err != nil {
		return decimal.Zero, false, status.Errorf(codes.InvalidArgument, "invalid %s %q: %v", field, raw, err)
	}
	if d.IsNegative() {
		return decimal.Zero, false, status.Errorf(codes.InvalidArgument, "%s must be non-negative", field)
	}
	return d.Round(scale), true, nil
}

// findAccountKeyTx 在事务内根据 account_id 查询账户业务维度键，以便与平台户一起按 id ASC 加锁。
func findAccountKeyTx(ctx context.Context, session sqlx.Session, accountID uint64) (accountKey, error) {
	var row struct {
		OwnerType      int64  `db:"owner_type"`
		OwnerID        int64  `db:"owner_id"`
		AccountSubType string `db:"account_sub_type"`
		Currency       string `db:"currency"`
	}
	err := session.QueryRowCtx(ctx, &row,
		`SELECT owner_type, owner_id, account_sub_type, currency FROM t_account WHERE id = ?`, accountID,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
			return accountKey{}, status.Errorf(codes.NotFound, "ledger account %d not found", accountID)
		}
		return accountKey{}, status.Errorf(codes.Internal, "lookup account %d failed: %v", accountID, err)
	}
	return accountKey{
		OwnerType: row.OwnerType,
		OwnerID:   row.OwnerID,
		SubType:   row.AccountSubType,
		Currency:  row.Currency,
	}, nil
}

// insertOpsJournalIdempotentTx 尝试插入全局幂等记账凭证（记录运营发起/审批人操作来源），冲突时回查原凭证号。
func insertOpsJournalIdempotentTx(
	ctx context.Context,
	session sqlx.Session,
	gen *idgen.Generator,
	bizType, bizNo string,
	subSeq uint32,
	merchantID uint64,
	currency string,
	totalAmount decimal.Decimal,
	operatorType int64,
	operatorID uint64,
	remark string,
) (journalNo string, duplicate bool, err error) {
	journalNo = gen.Next(idgen.PrefixLedgerJournal)
	_, err = session.ExecCtx(ctx,
		`INSERT INTO t_ledger_journal
			(journal_no, biz_type, biz_no, sub_seq, merchant_id, currency, total_amount, status, operator_type, operator_id, remark, posted_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		journalNo, bizType, bizNo, subSeq, merchantID, currency,
		totalAmount.StringFixed(money.DBAmountScale), operatorType, operatorID, remark, time.Now().UTC(),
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

// stateToAccountInfo 将已加锁的最新 AccountState 转换为带 6 位小数的响应视图。
func stateToAccountInfo(s kernel.AccountState) *pb.AccountInfo {
	return &pb.AccountInfo{
		Id:                    uint64(s.ID),
		AccountNo:             s.AccountNo,
		OwnerType:             int32(s.OwnerType),
		OwnerId:               uint64(s.OwnerID),
		AccountSubType:        s.AccountSubType,
		Currency:              s.Currency,
		AvailableBalance:      s.AvailableBalance.StringFixed(money.DBAmountScale),
		PendingBalance:        s.PendingBalance.StringFixed(money.DBAmountScale),
		FrozenBalance:         s.FrozenBalance.StringFixed(money.DBAmountScale),
		RollingReserveBalance: s.RollingReserveBalance.StringFixed(money.DBAmountScale),
		FixedReserveBalance:   s.FixedReserveBalance.StringFixed(money.DBAmountScale),
		AdvanceBalance:        s.AdvanceBalance.StringFixed(money.DBAmountScale),
		Status:                int32(s.Status),
	}
}

// findLiveAccountByID 直连 MySQL 读取实时账户记录（避免缓存延迟导致状态/余额误判）。
func findLiveAccountByID(ctx context.Context, db sqlx.SqlConn, accountID uint64) (*model.TAccount, error) {
	const q = `SELECT id, account_no, owner_type, owner_id, account_sub_type, currency,
	                  available_balance, pending_balance, frozen_balance,
	                  rolling_reserve_balance, fixed_reserve_balance, advance_balance,
	                  status, version, created_at, updated_at
	             FROM t_account
	            WHERE id = ?`
	var row model.TAccount
	if err := db.QueryRowCtx(ctx, &row, q, accountID); err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "ledger account %d not found", accountID)
		}
		return nil, status.Errorf(codes.Internal, "query ledger account %d failed: %v", accountID, err)
	}
	return &row, nil
}

// queryPagedRows 复用 Squirrel 分页计数与列表查询模板，消除台账查询重复样板代码。
func queryPagedRows[T any](
	ctx context.Context,
	db sqlx.SqlConn,
	table string,
	cols []string,
	cond sq.And,
	orderBy string,
	page, pageSize int64,
) (int64, []T, error) {
	_, size, offset := (dbx.PageReq{Page: page, PageSize: pageSize}).Normalize()

	countSQL, countArgs, err := dbx.Builder().Select("COUNT(*)").From(table).Where(cond).ToSql()
	if err != nil {
		return 0, nil, status.Errorf(codes.Internal, "build %s count sql: %v", table, err)
	}
	var total int64
	if err := db.QueryRowCtx(ctx, &total, countSQL, countArgs...); err != nil {
		return 0, nil, status.Errorf(codes.Internal, "count %s: %v", table, err)
	}
	if total == 0 {
		return 0, nil, nil
	}

	listSQL, listArgs, err := dbx.Builder().
		Select(cols...).
		From(table).
		Where(cond).
		OrderBy(orderBy).
		Limit(size).
		Offset(offset).
		ToSql()
	if err != nil {
		return 0, nil, status.Errorf(codes.Internal, "build %s list sql: %v", table, err)
	}
	var rows []T
	if err := db.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return 0, nil, status.Errorf(codes.Internal, "list %s: %v", table, err)
	}
	return total, rows, nil
}

func defaultAccountPolicyPB(acc *model.TAccount) *pb.AccountPolicyInfo {
	zeroAmt := decimal.Zero.StringFixed(money.DBAmountScale)
	zeroRate := decimal.Zero.StringFixed(money.DBRateScale)
	return &pb.AccountPolicyInfo{
		AccountId:             uint64(acc.Id),
		OwnerType:             int32(acc.OwnerType),
		OwnerId:               uint64(acc.OwnerId),
		Currency:              acc.Currency,
		SettleCycleType:       3,
		SettleDays:            0,
		SettleTime:            "00:00",
		SettleTimezone:        "UTC",
		RollingReserveEnabled: false,
		RollingReserveRate:    zeroRate,
		RollingReserveDays:    90,
		RollingReserveCap:     zeroAmt,
		FixedReserveTarget:    zeroAmt,
		FixedReserveAutoFill:  false,
		AdvanceEnabled:        false,
		AdvanceLimit:          zeroAmt,
		AdvanceAutoRepay:      true,
		WarnBalance:           zeroAmt,
		WithdrawFeeType:       1,
		WithdrawFeeRate:       zeroRate,
		WithdrawFeeFixed:      zeroAmt,
		WithdrawFxMarkup:      zeroRate,
	}
}

func toAccountPolicyInfo(p *model.TAccountPolicy) *pb.AccountPolicyInfo {
	if p == nil {
		return nil
	}
	return &pb.AccountPolicyInfo{
		Id:                    uint64(p.Id),
		AccountId:             uint64(p.AccountId),
		OwnerType:             int32(p.OwnerType),
		OwnerId:               uint64(p.OwnerId),
		Currency:              p.Currency,
		SettleCycleType:       int32(p.SettleCycleType),
		SettleDays:            uint32(p.SettleDays),
		SettleTime:            p.SettleTime,
		SettleTimezone:        p.SettleTimezone,
		RollingReserveEnabled: p.RollingReserveEnabled == 1,
		RollingReserveRate:    p.RollingReserveRate.StringFixed(money.DBRateScale),
		RollingReserveDays:    uint32(p.RollingReserveDays),
		RollingReserveCap:     p.RollingReserveCap.StringFixed(money.DBAmountScale),
		FixedReserveTarget:    p.FixedReserveTarget.StringFixed(money.DBAmountScale),
		FixedReserveAutoFill:  p.FixedReserveAutoFill == 1,
		AdvanceEnabled:        p.AdvanceEnabled == 1,
		AdvanceLimit:          p.AdvanceLimit.StringFixed(money.DBAmountScale),
		AdvanceAutoRepay:      p.AdvanceAutoRepay == 1,
		WarnBalance:           p.WarnBalance.StringFixed(money.DBAmountScale),
		WithdrawFeeType:       int32(p.WithdrawFeeType),
		WithdrawFeeRate:       p.WithdrawFeeRate.StringFixed(money.DBRateScale),
		WithdrawFeeFixed:      p.WithdrawFeeFixed.StringFixed(money.DBAmountScale),
		WithdrawFxMarkup:      p.WithdrawFxMarkup.StringFixed(money.DBRateScale),
		Remark:                p.Remark,
		CreatedAt:             formatTime(p.CreatedAt),
		UpdatedAt:             formatTime(p.UpdatedAt),
	}
}

func toFreezeRecordInfo(r *model.TLedgerFreezeRecord) *pb.FreezeRecordInfo {
	if r == nil {
		return nil
	}
	return &pb.FreezeRecordInfo{
		Id:              uint64(r.Id),
		FreezeNo:        r.FreezeNo,
		AccountId:       uint64(r.AccountId),
		OwnerType:       int32(r.OwnerType),
		OwnerId:         uint64(r.OwnerId),
		Currency:        r.Currency,
		FreezeType:      int32(r.FreezeType),
		BizNo:           r.BizNo,
		FreezeAmount:    r.FreezeAmount.StringFixed(money.DBAmountScale),
		UnfrozenAmount:  r.UnfrozenAmount.StringFixed(money.DBAmountScale),
		DeductedAmount:  r.DeductedAmount.StringFixed(money.DBAmountScale),
		RemainAmount:    r.RemainAmount.StringFixed(money.DBAmountScale),
		Status:          int32(r.Status),
		FreezeJournalNo: r.FreezeJournalNo,
		Reason:          r.Reason,
		OperatorType:    int32(r.OperatorType),
		OperatorId:      uint64(r.OperatorId),
		CreatedAt:       formatTime(r.CreatedAt),
		UpdatedAt:       formatTime(r.UpdatedAt),
	}
}

func toPendingItemInfo(r *model.TLedgerPendingItem) *pb.PendingItemInfo {
	if r == nil {
		return nil
	}
	return &pb.PendingItemInfo{
		Id:              uint64(r.Id),
		ItemNo:          r.ItemNo,
		AccountId:       uint64(r.AccountId),
		MerchantId:      uint64(r.MerchantId),
		Currency:        r.Currency,
		BizType:         r.BizType,
		BizNo:           r.BizNo,
		Amount:          r.Amount.StringFixed(money.DBAmountScale),
		SettledAmount:   r.SettledAmount.StringFixed(money.DBAmountScale),
		SettleAt:        formatTime(r.SettleAt),
		SettledAt:       formatNullTime(r.SettledAt),
		HoldJournalNo:   r.HoldJournalNo,
		SettleJournalNo: r.SettleJournalNo,
		Status:          int32(r.Status),
		Remark:          r.Remark,
		CreatedAt:       formatTime(r.CreatedAt),
	}
}

func toReserveRecordInfo(r *model.TLedgerReserveRecord) *pb.ReserveRecordInfo {
	if r == nil {
		return nil
	}
	return &pb.ReserveRecordInfo{
		Id:               uint64(r.Id),
		ReserveNo:        r.ReserveNo,
		AccountId:        uint64(r.AccountId),
		MerchantId:       uint64(r.MerchantId),
		Currency:         r.Currency,
		ReserveType:      int32(r.ReserveType),
		SourceType:       int32(r.SourceType),
		BizNo:            r.BizNo,
		Amount:           r.Amount.StringFixed(money.DBAmountScale),
		ReleasedAmount:   r.ReleasedAmount.StringFixed(money.DBAmountScale),
		DeductedAmount:   r.DeductedAmount.StringFixed(money.DBAmountScale),
		RemainAmount:     r.RemainAmount.StringFixed(money.DBAmountScale),
		ReleaseAt:        formatNullTime(r.ReleaseAt),
		ReleasedAt:       formatNullTime(r.ReleasedAt),
		Status:           int32(r.Status),
		HoldJournalNo:    r.HoldJournalNo,
		ReleaseJournalNo: r.ReleaseJournalNo,
		OperatorId:       uint64(r.OperatorId),
		Remark:           r.Remark,
		CreatedAt:        formatTime(r.CreatedAt),
	}
}

func toAdvanceRecordInfo(r *model.TLedgerAdvanceRecord) *pb.AdvanceRecordInfo {
	if r == nil {
		return nil
	}
	return &pb.AdvanceRecordInfo{
		Id:              uint64(r.Id),
		AdvanceNo:       r.AdvanceNo,
		AccountId:       uint64(r.AccountId),
		OwnerType:       int32(r.OwnerType),
		OwnerId:         uint64(r.OwnerId),
		Currency:        r.Currency,
		AdvanceType:     int32(r.AdvanceType),
		BizNo:           r.BizNo,
		PrincipalAmount: r.PrincipalAmount.StringFixed(money.DBAmountScale),
		FeeAmount:       r.FeeAmount.StringFixed(money.DBAmountScale),
		RepaidAmount:    r.RepaidAmount.StringFixed(money.DBAmountScale),
		RemainAmount:    r.RemainAmount.StringFixed(money.DBAmountScale),
		DueAt:           formatNullTime(r.DueAt),
		RepaidAt:        formatNullTime(r.RepaidAt),
		Status:          int32(r.Status),
		GrantJournalNo:  r.GrantJournalNo,
		OperatorId:      uint64(r.OperatorId),
		Remark:          r.Remark,
		CreatedAt:       formatTime(r.CreatedAt),
	}
}

func toPendingDeductInfo(r *model.TLedgerPendingDeduct) *pb.PendingDeductInfo {
	if r == nil {
		return nil
	}
	return &pb.PendingDeductInfo{
		Id:             uint64(r.Id),
		DeductNo:       r.DeductNo,
		AccountId:      uint64(r.AccountId),
		MerchantId:     uint64(r.MerchantId),
		Currency:       r.Currency,
		SourceType:     int32(r.SourceType),
		BizNo:          r.BizNo,
		TotalAmount:    r.TotalAmount.StringFixed(money.DBAmountScale),
		DeductedAmount: r.DeductedAmount.StringFixed(money.DBAmountScale),
		RemainAmount:   r.RemainAmount.StringFixed(money.DBAmountScale),
		Status:         int32(r.Status),
		LastJournalNo:  r.LastJournalNo,
		LastFailReason: r.LastFailReason,
		DeductedAt:     formatNullTime(r.DeductedAt),
		CreatedAt:      formatTime(r.CreatedAt),
	}
}

func toDepositOrderInfo(r *model.TLedgerDepositOrder) *pb.DepositOrderInfo {
	if r == nil {
		return nil
	}
	return &pb.DepositOrderInfo{
		Id:              uint64(r.Id),
		DepositNo:       r.DepositNo,
		AccountId:       uint64(r.AccountId),
		MerchantId:      uint64(r.MerchantId),
		MerchantNo:      r.MerchantNo,
		OriginCurrency:  r.OriginCurrency,
		OriginAmount:    r.OriginAmount.StringFixed(money.DBAmountScale),
		TargetCurrency:  r.TargetCurrency,
		FxRate:          r.FxRate.StringFixed(money.DBRateScale),
		CreditAmount:    r.CreditAmount.StringFixed(money.DBAmountScale),
		MerchantVoucher: nullableString(r.MerchantVoucher),
		PlatformVoucher: nullableString(r.PlatformVoucher),
		Status:          int32(r.Status),
		SourceChannel:   int32(r.SourceChannel),
		ExtRequestId:    nullableString(r.ExtRequestId),
		JournalNo:       r.JournalNo,
		RejectReason:    r.RejectReason,
		ApplicantId:     uint64(r.ApplicantId),
		ReviewerId:      uint64(r.ReviewerId),
		ReviewedAt:      formatNullTime(r.ReviewedAt),
		CompletedAt:     formatNullTime(r.CompletedAt),
		Remark:          r.Remark,
		CreatedAt:       formatTime(r.CreatedAt),
		UpdatedAt:       formatTime(r.UpdatedAt),
	}
}

func toWithdrawOrderInfo(r *model.TLedgerWithdrawOrder) *pb.WithdrawOrderInfo {
	if r == nil {
		return nil
	}
	return &pb.WithdrawOrderInfo{
		Id:              uint64(r.Id),
		WithdrawNo:      r.WithdrawNo,
		AccountId:       uint64(r.AccountId),
		MerchantId:      uint64(r.MerchantId),
		MerchantNo:      r.MerchantNo,
		Currency:        r.Currency,
		ApplyAmount:     r.ApplyAmount.StringFixed(money.DBAmountScale),
		FeeAmount:       r.FeeAmount.StringFixed(money.DBAmountScale),
		PayoutCurrency:  r.PayoutCurrency,
		BaseFxRate:      r.BaseFxRate.StringFixed(money.DBRateScale),
		FxMarkupRate:    r.FxMarkupRate.StringFixed(money.DBRateScale),
		FxRate:          r.FxRate.StringFixed(money.DBRateScale),
		PayoutAmount:    r.PayoutAmount.StringFixed(money.DBAmountScale),
		WalletAddress:   r.WalletAddress,
		WalletNetwork:   r.WalletNetwork,
		IsFirstTest:     r.IsFirstTest == 1,
		SourceChannel:   int32(r.SourceChannel),
		Status:          int32(r.Status),
		FreezeNo:        r.FreezeNo,
		JournalNo:       r.JournalNo,
		TransferVoucher: nullableString(r.TransferVoucher),
		TxHash:          r.TxHash,
		RejectReason:    r.RejectReason,
		ApplicantId:     uint64(r.ApplicantId),
		ReviewerId:      uint64(r.ReviewerId),
		ReviewedAt:      formatNullTime(r.ReviewedAt),
		PayerId:         uint64(r.PayerId),
		CompletedAt:     formatNullTime(r.CompletedAt),
		Remark:          r.Remark,
		CreatedAt:       formatTime(r.CreatedAt),
		UpdatedAt:       formatTime(r.UpdatedAt),
		ExtRequestId:    nullableString(r.ExtRequestId),
	}
}

func toAdjustOrderInfo(r *model.TLedgerAdjustOrder) *pb.AdjustOrderInfo {
	if r == nil {
		return nil
	}
	return &pb.AdjustOrderInfo{
		Id:            uint64(r.Id),
		AdjustNo:      r.AdjustNo,
		AccountId:     uint64(r.AccountId),
		OwnerType:     int32(r.OwnerType),
		OwnerId:       uint64(r.OwnerId),
		Currency:      r.Currency,
		PoolType:      int32(r.PoolType),
		Direction:     int32(r.Direction),
		AdjustType:    int32(r.AdjustType),
		Amount:        r.Amount.StringFixed(money.DBAmountScale),
		Status:        int32(r.Status),
		SourceChannel: int32(r.SourceChannel),
		ExtRequestId:  nullableString(r.ExtRequestId),
		JournalNo:     r.JournalNo,
		Reason:        r.Reason,
		Attachments:   nullableString(r.Attachments),
		ApplicantId:   uint64(r.ApplicantId),
		ReviewerId:    uint64(r.ReviewerId),
		ReviewedAt:    formatNullTime(r.ReviewedAt),
		RejectReason:  r.RejectReason,
		CreatedAt:     formatTime(r.CreatedAt),
		UpdatedAt:     formatTime(r.UpdatedAt),
	}
}

func appendTrimmedUpperFilter(cond sq.And, col, raw string) sq.And {
	if v := strings.ToUpper(strings.TrimSpace(raw)); v != "" {
		return append(cond, sq.Eq{col: v})
	}
	return cond
}

func appendTrimmedFilter(cond sq.And, col, raw string) sq.And {
	if v := strings.TrimSpace(raw); v != "" {
		return append(cond, sq.Eq{col: v})
	}
	return cond
}

// evictAccountCache 在事务提交后按账户 ID 主动淘汰账户行缓存，确保后续查询立即读到最新六池余额。
func evictAccountCache(ctx context.Context, svcCtx *svc.ServiceContext, accountID uint64) {
	if svcCtx == nil || svcCtx.AccountModel == nil || svcCtx.DB == nil || accountID == 0 {
		return
	}
	if acc, err := findLiveAccountByID(ctx, svcCtx.DB, accountID); err == nil && acc != nil {
		_ = svcCtx.AccountModel.EvictCache(ctx, acc)
	}
}

var _ = fmt.Sprintf
