package logic

import (
	"context"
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

// OperateFixedReserveLogic 负责人工定额保证金划转锁定（available -> fixed_reserve）与释放（fixed_reserve -> available）。
type OperateFixedReserveLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewOperateFixedReserveLogic 创建定额保证金运营处理器。
func NewOperateFixedReserveLogic(ctx context.Context, svcCtx *svc.ServiceContext) *OperateFixedReserveLogic {
	return &OperateFixedReserveLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// OperateFixedReserve 强幂等执行定额保证金划转或按 FIFO 释放既有锁定台账，并写入复式分录与 Outbox。
func (l *OperateFixedReserveLogic) OperateFixedReserve(in *pb.OperateFixedReserveReq) (*pb.OperateFixedReserveResp, error) {
	if in.AccountId == 0 {
		return nil, status.Error(codes.InvalidArgument, "account_id is required")
	}
	if in.Action != 1 && in.Action != 2 {
		return nil, status.Error(codes.InvalidArgument, "action must be 1(hold) or 2(release)")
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
		idemKey = l.svcCtx.IDGen.Next("RS")
	}
	bizType := kernel.BizFixedReserveHold
	if in.Action == 2 {
		bizType = kernel.BizFixedReserveRelease
	}

	var journalNo, reserveNo string
	var evictReserveNos []string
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
			2, in.OperatorId, strings.TrimSpace(in.Remark),
		)
		if err != nil {
			return err
		}
		if duplicate {
			_ = session.QueryRowCtx(ctx, &reserveNo,
				`SELECT reserve_no FROM t_ledger_reserve_record WHERE hold_journal_no = ? OR release_journal_no = ? LIMIT 1`,
				journalNo, journalNo,
			)
			return nil
		}

		opNo := l.svcCtx.IDGen.Next("RS")
		if in.Action == 1 {
			reserveNo = opNo
		}
		plan, err := kernel.PlanFixedReserveOp(kernel.FixedReserveOpInput{
			ReserveNo:       opNo,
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

		remark := strings.TrimSpace(in.Remark)
		if in.Action == 1 {
			if _, err := session.ExecCtx(ctx,
				`INSERT INTO t_ledger_reserve_record
					(reserve_no, account_id, merchant_id, currency, reserve_type, source_type, biz_no,
					 amount, released_amount, deducted_amount, remain_amount, status, hold_journal_no, operator_id, remark)
				 VALUES (?, ?, ?, ?, 2, 2, ?, ?, 0, 0, ?, 1, ?, ?, ?)`,
				reserveNo, acc.ID, acc.OwnerID, acc.Currency, idemKey,
				amt.StringFixed(money.DBAmountScale), amt.StringFixed(money.DBAmountScale),
				journalNo, in.OperatorId, remark,
			); err != nil {
				return err
			}
			evictReserveNos = append(evictReserveNos, reserveNo)
		} else {
			// 按先进先出（FIFO）同步核减在锁人工定额保证金台账的剩余锁定额
			var rows []struct {
				ID             int64           `db:"id"`
				ReserveNo      string          `db:"reserve_no"`
				ReleasedAmount decimal.Decimal `db:"released_amount"`
				RemainAmount   decimal.Decimal `db:"remain_amount"`
			}
			if err := session.QueryRowsCtx(ctx, &rows,
				`SELECT id, reserve_no, released_amount, remain_amount
				   FROM t_ledger_reserve_record
				  WHERE account_id = ? AND reserve_type = 2 AND status IN (1, 2)
				  ORDER BY created_at ASC, id ASC
				    FOR UPDATE`, acc.ID,
			); err != nil {
				return err
			}
			remToRelease := amt
			now := time.Now().UTC()
			for _, r := range rows {
				if remToRelease.LessThanOrEqual(decimal.Zero) {
					break
				}
				if r.RemainAmount.LessThanOrEqual(decimal.Zero) {
					continue
				}
				take := money.RoundAmount(decimal.Min(remToRelease, r.RemainAmount))
				newReleased := money.RoundAmount(r.ReleasedAmount.Add(take))
				newRemain := money.RoundAmount(r.RemainAmount.Sub(take))
				newStatus := int64(2) // 部分释放
				var releasedAt any
				if newRemain.IsZero() {
					newStatus = 3 // 已全部释放
					releasedAt = now
				}
				if _, err := session.ExecCtx(ctx,
					`UPDATE t_ledger_reserve_record
					    SET released_amount = ?,
					        remain_amount   = ?,
					        status          = ?,
					        released_at     = ?,
					        release_journal_no = ?
					  WHERE id = ?`,
					newReleased.StringFixed(money.DBAmountScale),
					newRemain.StringFixed(money.DBAmountScale),
					newStatus, releasedAt, journalNo, r.ID,
				); err != nil {
					return err
				}
				if reserveNo == "" {
					reserveNo = r.ReserveNo
				}
				evictReserveNos = append(evictReserveNos, r.ReserveNo)
				remToRelease = money.RoundAmount(remToRelease.Sub(take))
			}
		}

		return outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.fixed_reserve_operated", idemKey, map[string]any{
			"journal_no":  journalNo,
			"reserve_no":  reserveNo,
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
	for _, rNo := range evictReserveNos {
		if rec, err := l.svcCtx.ReserveModel.FindOneByReserveNo(l.ctx, rNo); err == nil {
			_ = l.svcCtx.ReserveModel.EvictCache(l.ctx, rec)
		}
	}

	return &pb.OperateFixedReserveResp{
		JournalNo: journalNo,
		ReserveNo: reserveNo,
		Account:   toAccountInfoFromModel(freshAcc),
	}, nil
}
