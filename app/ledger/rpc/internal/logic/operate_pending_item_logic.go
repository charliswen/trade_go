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

// OperatePendingItemLogic 支持财务运营对待结算批次（t_ledger_pending_item）执行立即提前结算、暂停释放或恢复释放。
type OperatePendingItemLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewOperatePendingItemLogic 创建待结算批次行内操作处理器。
func NewOperatePendingItemLogic(ctx context.Context, svcCtx *svc.ServiceContext) *OperatePendingItemLogic {
	return &OperatePendingItemLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// OperatePendingItem 执行 release_now（立即提前释放并走三级瀑布）/ pause（暂停释放 status=4）/ resume（恢复待结算 status=1）。
func (l *OperatePendingItemLogic) OperatePendingItem(in *pb.OperatePendingItemReq) (*pb.OperatePendingItemResp, error) {
	itemNo := strings.TrimSpace(in.ItemNo)
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if itemNo == "" || (action != "release_now" && action != "pause" && action != "resume") {
		return nil, status.Error(codes.InvalidArgument, "item_no and action(release_now|pause|resume) are required")
	}
	remark := strings.TrimSpace(in.Remark)

	var journalNo string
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
			Remark        string          `db:"remark"`
		}
		err := session.QueryRowCtx(ctx, &row,
			`SELECT id, item_no, account_id, merchant_id, currency, biz_no, amount, settled_amount, status, remark
			   FROM t_ledger_pending_item
			  WHERE item_no = ?
			    FOR UPDATE`, itemNo,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
				return status.Errorf(codes.NotFound, "pending item %s not found", itemNo)
			}
			return err
		}

		switch action {
		case "pause":
			if row.Status != 1 {
				return status.Errorf(codes.FailedPrecondition, "only pending(1) item can be paused, current status=%d", row.Status)
			}
			nextRemark := row.Remark
			if remark != "" {
				nextRemark = remark
			}
			_, err = session.ExecCtx(ctx,
				`UPDATE t_ledger_pending_item SET status = 4, remark = ? WHERE id = ? AND status = 1`,
				nextRemark, row.ID,
			)
			return err

		case "resume":
			if row.Status != 4 {
				return status.Errorf(codes.FailedPrecondition, "only paused(4) item can be resumed, current status=%d", row.Status)
			}
			nextRemark := row.Remark
			if remark != "" {
				nextRemark = remark
			}
			_, err = session.ExecCtx(ctx,
				`UPDATE t_ledger_pending_item SET status = 1, remark = ? WHERE id = ? AND status = 4`,
				nextRemark, row.ID,
			)
			return err

		case "release_now":
			if row.Status != 1 && row.Status != 4 {
				return status.Errorf(codes.FailedPrecondition, "pending item %s already finalized (status=%d)", itemNo, row.Status)
			}
			remain := money.RoundAmount(row.Amount.Sub(row.SettledAmount))
			if !remain.IsPositive() {
				return status.Errorf(codes.FailedPrecondition, "pending item %s has zero remaining amount", itemNo)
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

			var duplicate bool
			journalNo, duplicate, err = insertOpsJournalIdempotentTx(
				ctx, session, l.svcCtx.IDGen,
				kernel.BizSettleRelease, row.ItemNo, 1,
				uint64(row.MerchantID), row.Currency, remain,
				2, in.OperatorId, "运营人工提前释放待结算资金",
			)
			if err != nil {
				return err
			}
			now := time.Now().UTC()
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
					"提前结算释放自动补足定额保证金",
				); err != nil {
					return err
				}
				_ = outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.settlement_released", row.ItemNo, map[string]any{
					"item_no":         row.ItemNo,
					"biz_no":          row.BizNo,
					"journal_no":      journalNo,
					"merchant_id":     row.MerchantID,
					"currency":        row.Currency,
					"released_amount": remain.StringFixed(money.DBAmountScale),
					"manual":          true,
					"operator_id":     in.OperatorId,
				})
			}
			nextRemark := row.Remark
			if remark != "" {
				nextRemark = remark
			}
			_, err = session.ExecCtx(ctx,
				`UPDATE t_ledger_pending_item
				    SET settled_amount = amount, status = 2, settle_journal_no = ?, settled_at = ?, remark = ?
				  WHERE id = ?`,
				journalNo, now, nextRemark, row.ID,
			)
			return err
		}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}
	if mutatedAccID > 0 {
		evictAccountCache(l.ctx, l.svcCtx, mutatedAccID)
	}
	fresh, err := l.svcCtx.PendingItemModel.FindOneByItemNo(l.ctx, itemNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload pending item %s failed: %v", itemNo, err)
	}
	return &pb.OperatePendingItemResp{
		Item:      toPendingItemInfo(fresh),
		JournalNo: journalNo,
	}, nil
}
