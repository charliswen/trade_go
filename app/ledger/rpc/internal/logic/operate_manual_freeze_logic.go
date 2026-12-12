package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"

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

// OperateManualFreezeLogic 负责人工/风控余额冻结（available -> frozen）及按冻结单号或 FIFO 解冻（frozen -> available）。
type OperateManualFreezeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewOperateManualFreezeLogic 创建人工冻结/解冻处理器。
func NewOperateManualFreezeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *OperateManualFreezeLogic {
	return &OperateManualFreezeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// OperateManualFreeze 强幂等执行人工冻结或解冻操作，同步维护冻结台账与复式分录。
func (l *OperateManualFreezeLogic) OperateManualFreeze(in *pb.OperateManualFreezeReq) (*pb.OperateManualFreezeResp, error) {
	if in.AccountId == 0 {
		return nil, status.Error(codes.InvalidArgument, "account_id is required")
	}
	if in.Action != 1 && in.Action != 2 {
		return nil, status.Error(codes.InvalidArgument, "action must be 1(freeze) or 2(unfreeze)")
	}
	amt, err := parsePositiveDecimal(in.Amount, "amount")
	if err != nil {
		return nil, err
	}
	if in.OperatorId == 0 {
		return nil, status.Error(codes.InvalidArgument, "operator_id is required")
	}

	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if idemKey == "" {
		idemKey = l.svcCtx.IDGen.Next("FZ")
	}
	bizType := kernel.BizManualFreeze
	if in.Action == 2 {
		bizType = kernel.BizManualUnfreeze
	}

	var journalNo, freezeNo string
	var evictFreezeNos []string
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		key, err := findAccountKeyTx(ctx, session, in.AccountId)
		if err != nil {
			return err
		}
		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{key})
		if err != nil {
			return err
		}
		acc := accounts[key]

		var duplicate bool
		journalNo, duplicate, err = insertOpsJournalIdempotentTx(
			ctx, session, l.svcCtx.IDGen,
			bizType, idemKey, 1,
			uint64(acc.OwnerID), acc.Currency, amt,
			2, in.OperatorId, strings.TrimSpace(in.Reason),
		)
		if err != nil {
			return err
		}
		if duplicate {
			if targetFz := strings.TrimSpace(in.FreezeNo); targetFz != "" {
				freezeNo = targetFz
			} else {
				_ = session.QueryRowCtx(ctx, &freezeNo,
					`SELECT freeze_no FROM t_ledger_freeze_record WHERE freeze_journal_no = ? LIMIT 1`, journalNo,
				)
			}
			return nil
		}

		opFzNo := strings.TrimSpace(in.FreezeNo)
		if in.Action == 1 || opFzNo == "" {
			opFzNo = l.svcCtx.IDGen.Next("FZ")
		}
		if in.Action == 1 {
			freezeNo = opFzNo
		}

		// 解冻路径先锁台账并强制校验冻结类型与可解冻总额（严禁越权解冻代付/拒付/退款/提现等系统业务冻结）
		type lockedFreezeRow struct {
			ID             int64           `db:"id"`
			FreezeNo       string          `db:"freeze_no"`
			FreezeType     int64           `db:"freeze_type"`
			UnfrozenAmount decimal.Decimal `db:"unfrozen_amount"`
			DeductedAmount decimal.Decimal `db:"deducted_amount"`
			RemainAmount   decimal.Decimal `db:"remain_amount"`
		}
		var targetSingleRow *lockedFreezeRow
		var fifoRows []lockedFreezeRow

		if in.Action == 2 {
			if targetFzNo := strings.TrimSpace(in.FreezeNo); targetFzNo != "" {
				var fzRow lockedFreezeRow
				err := session.QueryRowCtx(ctx, &fzRow,
					`SELECT id, freeze_no, freeze_type, unfrozen_amount, deducted_amount, remain_amount
					   FROM t_ledger_freeze_record
					  WHERE freeze_no = ? AND account_id = ?
					    FOR UPDATE`, targetFzNo, acc.ID,
				)
				if err != nil {
					if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
						return status.Errorf(codes.NotFound, "freeze record %s not found on account %d", targetFzNo, acc.ID)
					}
					return err
				}
				if fzRow.FreezeType != kernel.FreezeTypeManual {
					return kernel.ErrNonManualFreezeDeny
				}
				if fzRow.RemainAmount.LessThan(amt) {
					return kernel.ErrInsufficientFrozen
				}
				targetSingleRow = &fzRow
			} else {
				if err := session.QueryRowsCtx(ctx, &fifoRows,
					`SELECT id, freeze_no, freeze_type, unfrozen_amount, deducted_amount, remain_amount
					   FROM t_ledger_freeze_record
					  WHERE account_id = ? AND freeze_type = ? AND status IN (1, 2)
					  ORDER BY created_at ASC, id ASC
					    FOR UPDATE`, acc.ID, kernel.FreezeTypeManual,
				); err != nil {
					return err
				}
				totalManualRemain := decimal.Zero
				for _, r := range fifoRows {
					if r.RemainAmount.IsPositive() {
						totalManualRemain = money.RoundAmount(totalManualRemain.Add(r.RemainAmount))
					}
				}
				if totalManualRemain.LessThan(amt) {
					return kernel.ErrInsufficientFrozen
				}
			}
		}

		plan, err := kernel.PlanManualFreezeOp(kernel.ManualFreezeOpInput{
			FreezeNo:        opFzNo,
			Action:          in.Action,
			Amount:          amt,
			MerchantAccount: acc,
		})
		if err != nil {
			return err
		}
		if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
			return err
		}

		reason := strings.TrimSpace(in.Reason)
		if in.Action == 1 {
			if _, err := session.ExecCtx(ctx,
				`INSERT INTO t_ledger_freeze_record
					(freeze_no, account_id, owner_type, owner_id, currency, freeze_type, biz_no,
					 freeze_amount, unfrozen_amount, deducted_amount, remain_amount, status, freeze_journal_no, reason, operator_type, operator_id)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, 1, ?, ?, 2, ?)`,
				freezeNo, acc.ID, acc.OwnerType, acc.OwnerID, acc.Currency, kernel.FreezeTypeManual,
				idemKey, amt.StringFixed(money.DBAmountScale), amt.StringFixed(money.DBAmountScale),
				journalNo, reason, in.OperatorId,
			); err != nil {
				return err
			}
			evictFreezeNos = append(evictFreezeNos, freezeNo)
		} else if targetSingleRow != nil {
			newUnfrozen := money.RoundAmount(targetSingleRow.UnfrozenAmount.Add(amt))
			newRemain := money.RoundAmount(targetSingleRow.RemainAmount.Sub(amt))
			newStatus := int64(kernel.FreezeStatusPartial)
			if newRemain.IsZero() {
				if targetSingleRow.DeductedAmount.IsPositive() {
					newStatus = kernel.FreezeStatusMixedComplete
				} else {
					newStatus = kernel.FreezeStatusAllUnfrozen
				}
			}
			if _, err := session.ExecCtx(ctx,
				`UPDATE t_ledger_freeze_record
				    SET unfrozen_amount = ?, remain_amount = ?, status = ?
				  WHERE id = ?`,
				newUnfrozen.StringFixed(money.DBAmountScale),
				newRemain.StringFixed(money.DBAmountScale),
				newStatus, targetSingleRow.ID,
			); err != nil {
				return err
			}
			freezeNo = targetSingleRow.FreezeNo
			evictFreezeNos = append(evictFreezeNos, targetSingleRow.FreezeNo)
		} else {
			// 未指定原冻结单号时，按已锁定的风控/人工冻结台账（freeze_type=4）严格 FIFO 全额核减
			rem := amt
			for _, r := range fifoRows {
				if rem.LessThanOrEqual(decimal.Zero) {
					break
				}
				if r.RemainAmount.LessThanOrEqual(decimal.Zero) {
					continue
				}
				take := money.RoundAmount(decimal.Min(rem, r.RemainAmount))
				newUnfrozen := money.RoundAmount(r.UnfrozenAmount.Add(take))
				newRemain := money.RoundAmount(r.RemainAmount.Sub(take))
				newStatus := int64(kernel.FreezeStatusPartial)
				if newRemain.IsZero() {
					if r.DeductedAmount.IsPositive() {
						newStatus = kernel.FreezeStatusMixedComplete
					} else {
						newStatus = kernel.FreezeStatusAllUnfrozen
					}
				}
				if _, err := session.ExecCtx(ctx,
					`UPDATE t_ledger_freeze_record
					    SET unfrozen_amount = ?, remain_amount = ?, status = ?
					  WHERE id = ?`,
					newUnfrozen.StringFixed(money.DBAmountScale),
					newRemain.StringFixed(money.DBAmountScale),
					newStatus, r.ID,
				); err != nil {
					return err
				}
				if freezeNo == "" {
					freezeNo = r.FreezeNo
				}
				evictFreezeNos = append(evictFreezeNos, r.FreezeNo)
				rem = money.RoundAmount(rem.Sub(take))
			}
		}

		return outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.manual_freeze_operated", idemKey, map[string]any{
			"journal_no":  journalNo,
			"freeze_no":   freezeNo,
			"account_id":  acc.ID,
			"action":      in.Action,
			"currency":    acc.Currency,
			"amount":      amt.StringFixed(money.DBAmountScale),
			"operator_id": in.OperatorId,
		})
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	freshAcc, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, in.AccountId)
	if err != nil {
		return nil, err
	}
	_ = l.svcCtx.AccountModel.EvictCache(l.ctx, freshAcc)
	for _, fzNo := range evictFreezeNos {
		if rec, err := l.svcCtx.FreezeModel.FindOneByFreezeNo(l.ctx, fzNo); err == nil {
			_ = l.svcCtx.FreezeModel.EvictCache(l.ctx, rec)
		}
	}

	return &pb.OperateManualFreezeResp{
		JournalNo: journalNo,
		FreezeNo:  freezeNo,
		Account:   toAccountInfoFromModel(freshAcc),
	}, nil
}
