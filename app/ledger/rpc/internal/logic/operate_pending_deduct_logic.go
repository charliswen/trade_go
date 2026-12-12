package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/money"
	"trade_go/pkg/outbox"
)

// OperatePendingDeductLogic 支持财务运营对待补扣欠款单（t_ledger_pending_deduct）执行立即追缴或人工核销作废。
type OperatePendingDeductLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewOperatePendingDeductLogic 创建待补扣欠款行内操作处理器。
func NewOperatePendingDeductLogic(ctx context.Context, svcCtx *svc.ServiceContext) *OperatePendingDeductLogic {
	return &OperatePendingDeductLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// OperatePendingDeduct 执行 collect_now（从商户当前可用余额足额/部分追缴，费用类精确入 PLATFORM_FEE）或 write_off（核销作废 status=5）。
func (l *OperatePendingDeductLogic) OperatePendingDeduct(in *pb.OperatePendingDeductReq) (*pb.OperatePendingDeductResp, error) {
	deductNo := strings.TrimSpace(in.DeductNo)
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if deductNo == "" || (action != "collect_now" && action != "write_off") {
		return nil, status.Error(codes.InvalidArgument, "deduct_no and action(collect_now|write_off) are required")
	}
	remark := strings.TrimSpace(in.Remark)

	var (
		collectedAmt decimal.Decimal
		journalNo    string
		mutatedAccID uint64
	)

	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		var row struct {
			ID           int64           `db:"id"`
			DeductNo     string          `db:"deduct_no"`
			AccountID    int64           `db:"account_id"`
			MerchantID   int64           `db:"merchant_id"`
			Currency     string          `db:"currency"`
			SourceType   int64           `db:"source_type"`
			RemainAmount decimal.Decimal `db:"remain_amount"`
			Status       int64           `db:"status"`
		}
		err := session.QueryRowCtx(ctx, &row,
			`SELECT id, deduct_no, account_id, merchant_id, currency, source_type, remain_amount, status
			   FROM t_ledger_pending_deduct
			  WHERE deduct_no = ?
			    FOR UPDATE`, deductNo,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
				return status.Errorf(codes.NotFound, "pending deduct %s not found", deductNo)
			}
			return err
		}
		if row.Status != 1 && row.Status != 3 {
			return status.Errorf(codes.FailedPrecondition, "pending deduct %s already finalized (status=%d)", deductNo, row.Status)
		}

		if action == "write_off" {
			reason := remark
			if reason == "" {
				reason = "written off by finance operator"
			}
			_, err = session.ExecCtx(ctx,
				`UPDATE t_ledger_pending_deduct
				    SET status = 5, remain_amount = 0, last_fail_reason = ?, deducted_at = ?
				  WHERE id = ?`,
				truncateLedgerStr(reason, 255), time.Now().UTC(), row.ID,
			)
			if err != nil {
				return err
			}
			return outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.pending_deduct_written_off", deductNo, map[string]any{
				"deduct_no":     deductNo,
				"merchant_id":   row.MerchantID,
				"currency":      row.Currency,
				"remain_amount": row.RemainAmount.StringFixed(money.DBAmountScale),
				"operator_id":   in.OperatorId,
				"remark":        reason,
			})
		}

		// collect_now：按当前商户可用余额尽量追缴（足额结清或部分追缴）
		if !row.RemainAmount.IsPositive() {
			return status.Errorf(codes.FailedPrecondition, "pending deduct %s has zero remaining amount", deductNo)
		}
		mKey, err := findAccountKeyTx(ctx, session, uint64(row.AccountID))
		if err != nil {
			return err
		}
		cKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformClearing, Currency: row.Currency}
		fKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformFee, Currency: row.Currency}
		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{mKey, cKey, fKey})
		if err != nil {
			return err
		}
		merchantAcc := accounts[mKey]
		mutatedAccID = uint64(merchantAcc.ID)

		if !merchantAcc.AvailableBalance.IsPositive() {
			return status.Error(codes.FailedPrecondition, "merchant available balance is zero, cannot collect pending deduct now")
		}
		take := money.RoundAmount(decimal.Min(merchantAcc.AvailableBalance, row.RemainAmount))
		if !take.IsPositive() {
			return status.Error(codes.FailedPrecondition, "collectible amount is zero")
		}

		var maxSubSeq uint32
		if err := session.QueryRowCtx(ctx, &maxSubSeq,
			`SELECT COALESCE(MAX(sub_seq), 0) FROM t_ledger_journal WHERE biz_type = ? AND biz_no = ?`,
			kernel.BizPendingDeductCollect, row.DeductNo,
		); err != nil {
			return err
		}
		opType := int64(1)
		if in.OperatorId > 0 {
			opType = 2
		}
		var duplicate bool
		journalNo, duplicate, err = insertOpsJournalIdempotentTx(
			ctx, session, l.svcCtx.IDGen,
			kernel.BizPendingDeductCollect, row.DeductNo, maxSubSeq+1,
			uint64(row.MerchantID), row.Currency, take,
			opType, in.OperatorId, "主动追缴商户待补扣欠款",
		)
		if err != nil {
			return err
		}
		if !duplicate {
			plan, err := kernel.PlanPendingDeductCollect(kernel.PendingDeductCollectInput{
				DeductNo:        row.DeductNo,
				SourceType:      row.SourceType,
				CollectAmount:   take,
				MerchantAccount: merchantAcc,
				ClearingAccount: accounts[cKey],
				FeeAccount:      accounts[fKey],
			})
			if err != nil {
				return err
			}
			if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
				return err
			}
		}

		newRemain := money.RoundAmount(row.RemainAmount.Sub(take))
		newStatus := int64(3) // 3: 部分已扣
		var doneAt sql.NullTime
		if newRemain.IsZero() {
			newStatus = 4 // 4: 已全部扣款
			doneAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
		}
		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_pending_deduct
			    SET deducted_amount = deducted_amount + ?,
			        remain_amount   = ?,
			        status          = ?,
			        last_journal_no = ?,
			        last_fail_reason = '',
			        deducted_at     = COALESCE(?, deducted_at)
			  WHERE id = ?`,
			take.StringFixed(money.DBAmountScale), newRemain.StringFixed(money.DBAmountScale),
			newStatus, journalNo, doneAt, row.ID,
		); err != nil {
			return err
		}
		collectedAmt = take
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}
	if mutatedAccID > 0 {
		evictAccountCache(l.ctx, l.svcCtx, mutatedAccID)
	}

	fresh, err := l.svcCtx.PendingDeductModel.FindOneByDeductNo(l.ctx, deductNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload pending deduct %s failed: %v", deductNo, err)
	}
	return &pb.OperatePendingDeductResp{
		Record:          toPendingDeductInfo(fresh),
		CollectedAmount: collectedAmt.StringFixed(money.DBAmountScale),
		JournalNo:       journalNo,
	}, nil
}

func truncateLedgerStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
