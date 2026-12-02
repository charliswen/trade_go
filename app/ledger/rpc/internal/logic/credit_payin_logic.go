package logic

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/ledger/kernel"
	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"
	"github.com/charliswen/trade_go/pkg/money"
	"github.com/charliswen/trade_go/pkg/outbox"
)

// CreditPayinLogic 负责代收成功入账的强一致复式记账（支持 T+N 待结算、T+0 三级瀑布抵扣、滚保封顶与全局幂等）。
type CreditPayinLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreditPayinLogic 创建代收入账处理器。
func NewCreditPayinLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreditPayinLogic {
	return &CreditPayinLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreditPayin 在单一本地事务内完成：按 id 升序锁账户 → 写入幂等凭证 → 精算滚保与三级瀑布 → 更新六池与分录 → 写专项台账与 Outbox。
func (l *CreditPayinLogic) CreditPayin(in *pb.CreditPayinReq) (*pb.CreditPayinResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if orderNo == "" || in.MerchantId == 0 || currency == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no, merchant_id and currency are required")
	}
	orderAmt, err := money.Parse(in.OrderAmount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid order_amount: %v", err)
	}
	feeAmt := decimal.Zero
	if strings.TrimSpace(in.MerchantFee) != "" {
		feeAmt, err = money.Parse(in.MerchantFee)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid merchant_fee: %v", err)
		}
	}

	var resp pb.CreditPayinResp
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		mKey := accountKey{OwnerType: kernel.OwnerMerchant, OwnerID: int64(in.MerchantId), SubType: kernel.SubTypeMain, Currency: currency}
		cKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformClearing, Currency: currency}
		fKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformFee, Currency: currency}
		aKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformAdvance, Currency: currency}

		// 1. 幂等确保商户户与平台科目户存在，并按 id ASC 升序加行锁防死锁
		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{mKey, cKey, fKey, aKey})
		if err != nil {
			return err
		}
		merchantAcc := accounts[mKey]

		// 2. 先以 (PAYIN_CREDIT, order_no, 1) 插入幂等凭证；若重复投递则直接返回原凭证号
		journalNo, duplicate, err := insertJournalIdempotentTx(
			ctx, session, l.svcCtx.IDGen,
			kernel.BizPayinCredit, orderNo, 1,
			in.MerchantId, currency, orderAmt, "代收成功入账",
		)
		if err != nil {
			return err
		}
		if duplicate {
			resp = pb.CreditPayinResp{
				JournalNo:            journalNo,
				NetCreditAmount:      decimal.Zero.StringFixed(6),
				RollingReserveAmount: decimal.Zero.StringFixed(6),
				AdvanceRepaidAmount:  decimal.Zero.StringFixed(6),
			}
			return nil
		}

		// 3. 加载结算/滚保/预支策略与 FIFO 待补扣/未结清预支台账（加行锁）
		policy, err := loadPolicyTx(ctx, session, merchantAcc.ID)
		if err != nil {
			return err
		}

		var deductRows []struct {
			ID           int64           `db:"id"`
			DeductNo     string          `db:"deduct_no"`
			RemainAmount decimal.Decimal `db:"remain_amount"`
		}
		if err := session.QueryRowsCtx(ctx, &deductRows,
			`SELECT id, deduct_no, remain_amount
			   FROM t_ledger_pending_deduct
			  WHERE account_id = ? AND status IN (1, 3) AND remain_amount > 0
			  ORDER BY created_at ASC, id ASC
			    FOR UPDATE`, merchantAcc.ID); err != nil {
			return err
		}
		pendingDeducts := make([]kernel.PendingDeductSnapshot, 0, len(deductRows))
		for _, r := range deductRows {
			pendingDeducts = append(pendingDeducts, kernel.PendingDeductSnapshot{
				ID: r.ID, DeductNo: r.DeductNo, RemainAmount: r.RemainAmount,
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
			    FOR UPDATE`, merchantAcc.ID); err != nil {
			return err
		}
		openAdvances := make([]kernel.AdvanceSnapshot, 0, len(advRows))
		for _, r := range advRows {
			openAdvances = append(openAdvances, kernel.AdvanceSnapshot{
				ID: r.ID, AdvanceNo: r.AdvanceNo, RemainAmount: r.RemainAmount,
			})
		}

		// 4. 调用纯精算引擎生成并校验平衡分录计划
		now := time.Now().UTC()
		plan, err := kernel.PlanPayinCredit(kernel.PayinCreditInput{
			OrderNo:         orderNo,
			Currency:        currency,
			OrderAmount:     orderAmt,
			MerchantFee:     feeAmt,
			Now:             now,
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

		// 5. 原子更新账户六池余额并落盘复式分录明细
		if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
			return err
		}

		// 6. 联动更新专项台账：待结算台账、滚动保证金台账、定额保证金台账、待补扣与预支台账
		if plan.SettleToPending && plan.NetCreditAmount.GreaterThan(decimal.Zero) {
			itemNo := l.svcCtx.IDGen.Next("PI")
			if _, err := session.ExecCtx(ctx,
				`INSERT INTO t_ledger_pending_item
					(item_no, account_id, merchant_id, currency, biz_type, biz_no, amount, settled_amount, settle_at, hold_journal_no, status, remark)
				 VALUES (?, ?, ?, ?, 'PAYIN', ?, ?, 0, ?, ?, 1, '代收T+N入待结算')`,
				itemNo, merchantAcc.ID, in.MerchantId, currency, orderNo,
				plan.NetCreditAmount.StringFixed(6), plan.SettleAt, journalNo,
			); err != nil {
				return err
			}
		}

		if plan.RollingReserveAmount.GreaterThan(decimal.Zero) {
			resNo := l.svcCtx.IDGen.Next("RR")
			if _, err := session.ExecCtx(ctx,
				`INSERT INTO t_ledger_reserve_record
					(reserve_no, account_id, merchant_id, currency, reserve_type, source_type, biz_no, amount, released_amount, deducted_amount, remain_amount, release_at, status, hold_journal_no, operator_id, remark)
				 VALUES (?, ?, ?, ?, 1, 1, ?, ?, 0, 0, ?, ?, 1, ?, 0, '代收自动计提滚动保证金')`,
				resNo, merchantAcc.ID, in.MerchantId, currency, orderNo,
				plan.RollingReserveAmount.StringFixed(6), plan.RollingReserveAmount.StringFixed(6),
				plan.RollingReleaseAt, journalNo,
			); err != nil {
				return err
			}
		}

		if plan.FixedReserveFilled.GreaterThan(decimal.Zero) {
			resNo := l.svcCtx.IDGen.Next("FR")
			if _, err := session.ExecCtx(ctx,
				`INSERT INTO t_ledger_reserve_record
					(reserve_no, account_id, merchant_id, currency, reserve_type, source_type, biz_no, amount, released_amount, deducted_amount, remain_amount, release_at, status, hold_journal_no, operator_id, remark)
				 VALUES (?, ?, ?, ?, 2, 4, ?, ?, 0, 0, ?, NULL, 1, ?, 0, '结算入账缺口自动补足定额保证金')`,
				resNo, merchantAcc.ID, in.MerchantId, currency, orderNo,
				plan.FixedReserveFilled.StringFixed(6), plan.FixedReserveFilled.StringFixed(6), journalNo,
			); err != nil {
				return err
			}
		}

		for _, d := range plan.PendingDeductApplies {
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

		for _, a := range plan.AdvanceRepayApplies {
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

		// 7. 写入本地事务 Outbox 事件（供返佣/统计/审计下游可靠消费）
		eventID := l.svcCtx.IDGen.Next("EV")
		if err := outbox.InsertSessionTx(ctx, session, eventID, "trade.ledger.payin_credited", orderNo, map[string]any{
			"journal_no":             journalNo,
			"order_no":               orderNo,
			"merchant_id":            in.MerchantId,
			"currency":               currency,
			"order_amount":           orderAmt.StringFixed(6),
			"merchant_fee":           feeAmt.StringFixed(6),
			"net_credit_amount":      plan.NetCreditAmount.StringFixed(6),
			"rolling_reserve_amount": plan.RollingReserveAmount.StringFixed(6),
			"advance_repaid_amount":  plan.AdvanceRepaidTotal.StringFixed(6),
			"trace_id":               in.TraceId,
		}); err != nil {
			return err
		}

		resp = pb.CreditPayinResp{
			JournalNo:            journalNo,
			NetCreditAmount:      plan.NetCreditAmount.StringFixed(6),
			RollingReserveAmount: plan.RollingReserveAmount.StringFixed(6),
			AdvanceRepaidAmount:  plan.AdvanceRepaidTotal.StringFixed(6),
		}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}
	return &resp, nil
}
