package logic

import (
	"context"
	"database/sql"
	"errors"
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

// RunDueReservesLogic 批量扫描并释放已到期的滚动保证金（t_ledger_reserve_record, reserve_type=1），
// 将资金从滚动保证金池释放至可用余额并自动执行三级抵扣瀑布（待补扣 -> 预支归还 -> 定额保补足）。
type RunDueReservesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewRunDueReservesLogic 创建到期滚动保证金释放批处理处理器。
func NewRunDueReservesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RunDueReservesLogic {
	return &RunDueReservesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// RunDueReserves 捞取到期滚动保证金记录，逐条在独立事务内强幂等释放至可用余额。
func (l *RunDueReservesLogic) RunDueReserves(in *pb.RunDueReservesReq) (*pb.RunDueReservesResp, error) {
	limit := int(in.GetLimit())
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}

	now := time.Now().UTC()
	var reserveNos []string
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &reserveNos,
		`SELECT reserve_no
		   FROM t_ledger_reserve_record
		  WHERE reserve_type = 1 AND status = 1 AND release_at IS NOT NULL AND release_at <= ? AND remain_amount > 0
		  ORDER BY release_at ASC, id ASC
		  LIMIT ?`,
		now, limit,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "query due rolling reserves failed: %v", err)
	}

	var processed, failed uint32
	totalReleased := decimal.Zero

	for _, reserveNo := range reserveNos {
		relAmt, err := l.releaseOneRollingReserve(reserveNo)
		if err != nil {
			failed++
			l.Errorf("release due rolling reserve %s failed: %v", reserveNo, err)
			continue
		}
		if relAmt.IsPositive() {
			processed++
			totalReleased = money.RoundAmount(totalReleased.Add(relAmt))
		}
	}

	return &pb.RunDueReservesResp{
		ProcessedCount:      processed,
		FailedCount:         failed,
		TotalReleasedAmount: totalReleased.StringFixed(money.DBAmountScale),
	}, nil
}

func (l *RunDueReservesLogic) releaseOneRollingReserve(reserveNo string) (decimal.Decimal, error) {
	releasedAmt := decimal.Zero
	var mutatedAccID uint64

	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		var row struct {
			ID             int64           `db:"id"`
			ReserveNo      string          `db:"reserve_no"`
			AccountID      int64           `db:"account_id"`
			MerchantID     int64           `db:"merchant_id"`
			Currency       string          `db:"currency"`
			ReserveType    int64           `db:"reserve_type"`
			BizNo          string          `db:"biz_no"`
			ReleasedAmount decimal.Decimal `db:"released_amount"`
			RemainAmount   decimal.Decimal `db:"remain_amount"`
			ReleaseAt      sql.NullTime    `db:"release_at"`
			Status         int64           `db:"status"`
		}
		err := session.QueryRowCtx(ctx, &row,
			`SELECT id, reserve_no, account_id, merchant_id, currency, reserve_type, biz_no, released_amount, remain_amount, release_at, status
			   FROM t_ledger_reserve_record
			  WHERE reserve_no = ?
			    FOR UPDATE`, reserveNo,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
				return nil
			}
			return err
		}
		if row.ReserveType != 1 || row.Status != 1 || !row.ReleaseAt.Valid || !row.RemainAmount.IsPositive() {
			return nil
		}
		now := time.Now().UTC()
		if row.ReleaseAt.Time.UTC().After(now) {
			return nil
		}

		mKey, err := findAccountKeyTx(ctx, session, uint64(row.AccountID))
		if err != nil {
			return err
		}
		cKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformClearing, Currency: row.Currency}
		fKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformFee, Currency: row.Currency}
		aKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformAdvance, Currency: row.Currency}

		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{mKey, cKey, fKey, aKey})
		if err != nil {
			return err
		}
		merchantAcc := accounts[mKey]
		mutatedAccID = uint64(merchantAcc.ID)

		journalNo, duplicate, err := insertJournalIdempotentTx(
			ctx, session, l.svcCtx.IDGen,
			kernel.BizReserveRelease, row.ReserveNo, 1,
			uint64(row.MerchantID), row.Currency, row.RemainAmount, "滚动保证金到期自动释放",
		)
		if err != nil {
			return err
		}
		if !duplicate {
			policy, err := loadPolicyTx(ctx, session, merchantAcc.ID)
			if err != nil {
				return err
			}
			pendingDeducts, openAdvances, err := loadWaterfallSnapshotsTx(ctx, session, merchantAcc.ID)
			if err != nil {
				return err
			}
			plan, err := kernel.PlanPoolReleaseWithWaterfall(kernel.PoolReleaseInput{
				BizType:         kernel.BizReserveRelease,
				BizNo:           row.ReserveNo,
				SourcePool:      kernel.PoolRollingReserve,
				ReleaseAmount:   row.RemainAmount,
				MerchantAccount: merchantAcc,
				ClearingAccount: accounts[cKey],
				FeeAccount:      accounts[fKey],
				AdvanceAccount:  accounts[aKey],
				Policy:          policy,
				PendingDeducts:  pendingDeducts,
				OpenAdvances:    openAdvances,
			})
			if err != nil {
				return err
			}
			if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
				return err
			}
			if err := applyWaterfallSubLedgersTx(
				ctx, session, l.svcCtx.IDGen, now, journalNo, row.ReserveNo, merchantAcc,
				plan.PendingDeductApplies, plan.AdvanceRepayApplies, plan.FixedReserveFilled,
				"滚动保证金到期释放自动补足定额保证金",
			); err != nil {
				return err
			}
			if err := outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.reserve_released", row.ReserveNo, map[string]any{
				"reserve_no":           row.ReserveNo,
				"biz_no":               row.BizNo,
				"journal_no":           journalNo,
				"merchant_id":          row.MerchantID,
				"currency":             row.Currency,
				"released_amount":      row.RemainAmount.StringFixed(money.DBAmountScale),
				"pending_deduct_total": plan.PendingDeductTotal.StringFixed(money.DBAmountScale),
				"advance_repaid_total": plan.AdvanceRepaidTotal.StringFixed(money.DBAmountScale),
				"fixed_reserve_filled": plan.FixedReserveFilled.StringFixed(money.DBAmountScale),
			}); err != nil {
				return err
			}
		}

		newReleased := money.RoundAmount(row.ReleasedAmount.Add(row.RemainAmount))
		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_reserve_record
			    SET released_amount    = ?,
			        remain_amount      = 0,
			        status             = 3,
			        release_journal_no = ?,
			        released_at        = ?
			  WHERE id = ?`,
			newReleased.StringFixed(money.DBAmountScale), journalNo, now, row.ID,
		); err != nil {
			return err
		}
		releasedAmt = row.RemainAmount
		return nil
	})
	if txErr != nil {
		return decimal.Zero, txErr
	}
	if mutatedAccID > 0 {
		if acc, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, mutatedAccID); err == nil {
			_ = l.svcCtx.AccountModel.EvictCache(l.ctx, acc)
		}
	}
	return releasedAmt, nil
}
