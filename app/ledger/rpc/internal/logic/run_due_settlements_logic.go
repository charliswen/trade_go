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

// RunDueSettlementsLogic 批量扫描并释放已到期的 D+N/T+N 待结算台账（t_ledger_pending_item），
// 将资金从待结算池转入可用池并自动执行「待补扣 -> 预支归还 -> 定额保补足」三级瀑布。
type RunDueSettlementsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewRunDueSettlementsLogic 创建到期结算释放批处理处理器。
func NewRunDueSettlementsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RunDueSettlementsLogic {
	return &RunDueSettlementsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// RunDueSettlements 捞取到期未结清的 t_ledger_pending_item，逐条在独立事务内强幂等释放至可用余额。
func (l *RunDueSettlementsLogic) RunDueSettlements(in *pb.RunDueSettlementsReq) (*pb.RunDueSettlementsResp, error) {
	limit := int(in.GetLimit())
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}

	now := time.Now().UTC()
	var itemNos []string
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &itemNos,
		`SELECT item_no
		   FROM t_ledger_pending_item
		  WHERE status = 1 AND settle_at <= ?
		  ORDER BY settle_at ASC, id ASC
		  LIMIT ?`,
		now, limit,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "query due pending items failed: %v", err)
	}

	var processed, failed uint32
	totalReleased := decimal.Zero

	for _, itemNo := range itemNos {
		relAmt, err := l.releaseOnePendingItem(itemNo)
		if err != nil {
			failed++
			l.Errorf("release due pending item %s failed: %v", itemNo, err)
			continue
		}
		if relAmt.IsPositive() {
			processed++
			totalReleased = money.RoundAmount(totalReleased.Add(relAmt))
		}
	}

	return &pb.RunDueSettlementsResp{
		ProcessedCount:      processed,
		FailedCount:         failed,
		TotalReleasedAmount: totalReleased.StringFixed(money.DBAmountScale),
	}, nil
}

func (l *RunDueSettlementsLogic) releaseOnePendingItem(itemNo string) (decimal.Decimal, error) {
	releasedAmt := decimal.Zero
	var mutatedAccID uint64

	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		var row struct {
			ID            int64           `db:"id"`
			ItemNo        string          `db:"item_no"`
			AccountID     int64           `db:"account_id"`
			MerchantID    int64           `db:"merchant_id"`
			Currency      string          `db:"currency"`
			BizNo         string          `db:"biz_no"`
			Amount        decimal.Decimal `db:"amount"`
			SettledAmount decimal.Decimal `db:"settled_amount"`
			Status        int64           `db:"status"`
			SettleAt      time.Time       `db:"settle_at"`
		}
		err := session.QueryRowCtx(ctx, &row,
			`SELECT id, item_no, account_id, merchant_id, currency, biz_no, amount, settled_amount, status, settle_at
			   FROM t_ledger_pending_item
			  WHERE item_no = ?
			    FOR UPDATE`, itemNo,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
				return nil
			}
			return err
		}
		if row.Status != 1 {
			return nil
		}
		now := time.Now().UTC()
		if row.SettleAt.UTC().After(now) {
			return nil
		}

		remain := money.RoundAmount(row.Amount.Sub(row.SettledAmount))
		if !remain.IsPositive() {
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
			kernel.BizSettleRelease, row.ItemNo, 1,
			uint64(row.MerchantID), row.Currency, remain, "待结算资金到期释放",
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
				BizType:         kernel.BizSettleRelease,
				BizNo:           row.ItemNo,
				SourcePool:      kernel.PoolPending,
				ReleaseAmount:   remain,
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
				ctx, session, l.svcCtx.IDGen, now, journalNo, row.ItemNo, merchantAcc,
				plan.PendingDeductApplies, plan.AdvanceRepayApplies, plan.FixedReserveFilled,
				"到期结算释放自动补足定额保证金",
			); err != nil {
				return err
			}
			if err := outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.settlement_released", row.ItemNo, map[string]any{
				"item_no":              row.ItemNo,
				"biz_no":               row.BizNo,
				"journal_no":           journalNo,
				"merchant_id":          row.MerchantID,
				"currency":             row.Currency,
				"released_amount":      remain.StringFixed(money.DBAmountScale),
				"pending_deduct_total": plan.PendingDeductTotal.StringFixed(money.DBAmountScale),
				"advance_repaid_total": plan.AdvanceRepaidTotal.StringFixed(money.DBAmountScale),
				"fixed_reserve_filled": plan.FixedReserveFilled.StringFixed(money.DBAmountScale),
			}); err != nil {
				return err
			}
		}

		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_pending_item
			    SET settled_amount    = amount,
			        status            = 2,
			        settle_journal_no = ?,
			        settled_at        = ?
			  WHERE id = ?`,
			journalNo, now, row.ID,
		); err != nil {
			return err
		}
		releasedAmt = remain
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
