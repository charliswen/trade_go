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

// OperateReserveRecordLogic 支持财务运营对滚动保证金台账（t_ledger_reserve_record, reserve_type=1）执行立即释放、暂停释放或恢复释放。
type OperateReserveRecordLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewOperateReserveRecordLogic 创建保证金台账行内操作处理器。
func NewOperateReserveRecordLogic(ctx context.Context, svcCtx *svc.ServiceContext) *OperateReserveRecordLogic {
	return &OperateReserveRecordLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// OperateReserveRecord 执行滚动保证金单的 release_now / pause / resume 操作（定额保证金请走 OperateFixedReserve）。
func (l *OperateReserveRecordLogic) OperateReserveRecord(in *pb.OperateReserveRecordReq) (*pb.OperateReserveRecordResp, error) {
	reserveNo := strings.TrimSpace(in.ReserveNo)
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if reserveNo == "" || (action != "release_now" && action != "pause" && action != "resume") {
		return nil, status.Error(codes.InvalidArgument, "reserve_no and action(release_now|pause|resume) are required")
	}
	remark := strings.TrimSpace(in.Remark)

	var journalNo string
	var mutatedAccID uint64
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		var row struct {
			ID           int64           `db:"id"`
			ReserveNo    string          `db:"reserve_no"`
			AccountID    int64           `db:"account_id"`
			MerchantID   int64           `db:"merchant_id"`
			Currency     string          `db:"currency"`
			ReserveType  int64           `db:"reserve_type"`
			BizNo        string          `db:"biz_no"`
			RemainAmount decimal.Decimal `db:"remain_amount"`
			Status       int64           `db:"status"`
			Remark       string          `db:"remark"`
		}
		err := session.QueryRowCtx(ctx, &row,
			`SELECT id, reserve_no, account_id, merchant_id, currency, reserve_type, biz_no, remain_amount, status, remark
			   FROM t_ledger_reserve_record
			  WHERE reserve_no = ?
			    FOR UPDATE`, reserveNo,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
				return status.Errorf(codes.NotFound, "reserve record %s not found", reserveNo)
			}
			return err
		}
		if row.ReserveType != 1 {
			return status.Error(codes.FailedPrecondition, "fixed reserve record must be operated via OperateFixedReserve")
		}

		switch action {
		case "pause":
			if row.Status != 1 && row.Status != 2 {
				return status.Errorf(codes.FailedPrecondition, "only active rolling reserve can be paused (status=%d)", row.Status)
			}
			nextRemark := row.Remark
			if remark != "" {
				nextRemark = remark
			}
			_, err = session.ExecCtx(ctx,
				`UPDATE t_ledger_reserve_record SET status = 5, remark = ? WHERE id = ?`,
				nextRemark, row.ID,
			)
			return err

		case "resume":
			if row.Status != 5 {
				return status.Errorf(codes.FailedPrecondition, "only paused(5) reserve can be resumed (status=%d)", row.Status)
			}
			nextRemark := row.Remark
			if remark != "" {
				nextRemark = remark
			}
			_, err = session.ExecCtx(ctx,
				`UPDATE t_ledger_reserve_record SET status = 1, remark = ? WHERE id = ?`,
				nextRemark, row.ID,
			)
			return err

		case "release_now":
			if row.Status != 1 && row.Status != 2 && row.Status != 5 {
				return status.Errorf(codes.FailedPrecondition, "reserve record %s already finalized (status=%d)", reserveNo, row.Status)
			}
			if !row.RemainAmount.IsPositive() {
				return status.Errorf(codes.FailedPrecondition, "reserve record %s has zero remaining amount", reserveNo)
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
				kernel.BizReserveRelease, row.ReserveNo, 1,
				uint64(row.MerchantID), row.Currency, row.RemainAmount,
				2, in.OperatorId, "运营人工提前释放滚动保证金",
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
					"提前释放滚动保证金自动补足定额保证金",
				); err != nil {
					return err
				}
				_ = outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.reserve_released", row.ReserveNo, map[string]any{
					"reserve_no":      row.ReserveNo,
					"biz_no":          row.BizNo,
					"journal_no":      journalNo,
					"merchant_id":     row.MerchantID,
					"currency":        row.Currency,
					"released_amount": row.RemainAmount.StringFixed(money.DBAmountScale),
					"manual":          true,
					"operator_id":     in.OperatorId,
				})
			}
			nextRemark := row.Remark
			if remark != "" {
				nextRemark = remark
			}
			_, err = session.ExecCtx(ctx,
				`UPDATE t_ledger_reserve_record
				    SET released_amount = released_amount + remain_amount,
				        remain_amount   = 0,
				        status          = 3,
				        release_journal_no = ?,
				        released_at     = ?,
				        remark          = ?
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
	fresh, err := l.svcCtx.ReserveModel.FindOneByReserveNo(l.ctx, reserveNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload reserve record %s failed: %v", reserveNo, err)
	}
	return &pb.OperateReserveRecordResp{
		Record:    toReserveRecordInfo(fresh),
		JournalNo: journalNo,
	}, nil
}
