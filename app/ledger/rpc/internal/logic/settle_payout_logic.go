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

	"github.com/charliswen/trade_go/app/ledger/kernel"
	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"
	"github.com/charliswen/trade_go/pkg/money"
	"github.com/charliswen/trade_go/pkg/outbox"
)

// SettlePayoutLogic 负责代付明确终态结算（SUCCESS 实扣 / FINAL_FAIL 解冻退回 / PARTIAL_SUCCESS 两段式处理）。
// 资金安全铁律：严禁接受 UNKNOWN 状态触发余额解冻或退回。
type SettlePayoutLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSettlePayoutLogic 创建代付终态结算处理器。
func NewSettlePayoutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SettlePayoutLogic {
	return &SettlePayoutLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SettlePayout 在单一本地事务内按序锁账户与冻结台账、校验终态与可释放余额、落盘复式分录与 Outbox。
func (l *SettlePayoutLogic) SettlePayout(in *pb.SettlePayoutReq) (*pb.SettlePayoutResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	outcome := strings.ToUpper(strings.TrimSpace(in.Outcome))
	if orderNo == "" || in.MerchantId == 0 || currency == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no, merchant_id and currency are required")
	}
	if outcome == "UNKNOWN" {
		return nil, status.Error(codes.InvalidArgument, kernel.ErrUnknownOutcomeDeny.Error())
	}

	deductAmt := decimal.Zero
	var err error
	if strings.TrimSpace(in.DeductAmount) != "" {
		if deductAmt, err = money.Parse(in.DeductAmount); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid deduct_amount: %v", err)
		}
	}
	unfreezeAmt := decimal.Zero
	if strings.TrimSpace(in.UnfreezeAmount) != "" {
		if unfreezeAmt, err = money.Parse(in.UnfreezeAmount); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid unfreeze_amount: %v", err)
		}
	}
	feeAmt := decimal.Zero
	if strings.TrimSpace(in.MerchantFee) != "" {
		if feeAmt, err = money.Parse(in.MerchantFee); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid merchant_fee: %v", err)
		}
	}

	var bizType string
	switch outcome {
	case "SUCCESS":
		bizType = kernel.BizPayoutSettle
	case "FINAL_FAIL":
		bizType = kernel.BizPayoutUnfreeze
	case "PARTIAL_SUCCESS":
		bizType = kernel.BizPayoutPartial
	default:
		return nil, status.Errorf(codes.InvalidArgument, "unsupported payout outcome: %q", in.Outcome)
	}

	subSeq := in.SubSeq
	if subSeq == 0 {
		subSeq = 1
	}

	var resp pb.SettlePayoutResp
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		mKey := accountKey{OwnerType: kernel.OwnerMerchant, OwnerID: int64(in.MerchantId), SubType: kernel.SubTypeMain, Currency: currency}
		cKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformClearing, Currency: currency}
		fKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformFee, Currency: currency}

		// 1. 按 id ASC 升序锁商户户与平台清算/手续费户
		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{mKey, cKey, fKey})
		if err != nil {
			return err
		}
		merchantAcc := accounts[mKey]

		// 2. 幂等凭证校验：(bizType, order_no, subSeq)
		totalMoved := money.RoundAmount(deductAmt.Add(unfreezeAmt))
		journalNo, duplicate, err := insertJournalIdempotentTx(
			ctx, session, l.svcCtx.IDGen,
			bizType, orderNo, subSeq,
			in.MerchantId, currency, totalMoved, "代付终态结算:"+outcome,
		)
		if err != nil {
			return err
		}
		if duplicate {
			resp = pb.SettlePayoutResp{JournalNo: journalNo}
			return nil
		}

		// 3. 锁定原代付冻结台账（freeze_type=1）
		var fzRow struct {
			ID             int64           `db:"id"`
			FreezeNo       string          `db:"freeze_no"`
			FreezeAmount   decimal.Decimal `db:"freeze_amount"`
			UnfrozenAmount decimal.Decimal `db:"unfrozen_amount"`
			DeductedAmount decimal.Decimal `db:"deducted_amount"`
			RemainAmount   decimal.Decimal `db:"remain_amount"`
			Status         int64           `db:"status"`
		}
		if err := session.QueryRowCtx(ctx, &fzRow,
			`SELECT id, freeze_no, freeze_amount, unfrozen_amount, deducted_amount, remain_amount, status
			   FROM t_ledger_freeze_record
			  WHERE account_id = ? AND freeze_type = 1 AND biz_no = ?
			    FOR UPDATE`, merchantAcc.ID, orderNo,
		); err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
				return kernel.ErrInsufficientFrozen
			}
			return err
		}

		// 4. 调用纯精算引擎生成并校验平衡分录计划
		plan, err := kernel.PlanPayoutSettle(kernel.PayoutSettleInput{
			OrderNo:         orderNo,
			Currency:        currency,
			Outcome:         outcome,
			DeductAmount:    deductAmt,
			MerchantFee:     feeAmt,
			UnfreezeAmount:  unfreezeAmt,
			MerchantAccount: merchantAcc,
			ClearingAccount: accounts[cKey],
			FeeAccount:      accounts[fKey],
			Freeze: kernel.FreezeSnapshot{
				ID:             fzRow.ID,
				FreezeNo:       fzRow.FreezeNo,
				FreezeAmount:   fzRow.FreezeAmount,
				UnfrozenAmount: fzRow.UnfrozenAmount,
				DeductedAmount: fzRow.DeductedAmount,
				RemainAmount:   fzRow.RemainAmount,
				Status:         fzRow.Status,
			},
		})
		if err != nil {
			return err
		}

		// 5. 原子更新账户余额并写入复式分录
		if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
			return err
		}

		// 6. 推进冻结台账已实扣/已解冻/剩余冻结金额与状态
		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_freeze_record
			    SET unfrozen_amount = ?,
			        deducted_amount = ?,
			        remain_amount   = ?,
			        status          = ?
			  WHERE id = ?`,
			plan.NewUnfrozen.StringFixed(6), plan.NewDeducted.StringFixed(6),
			plan.NewRemain.StringFixed(6), plan.NewFreezeStatus, fzRow.ID,
		); err != nil {
			return err
		}

		// 7. 写入结算完成 Outbox 事件
		eventID := l.svcCtx.IDGen.Next("EV")
		if err := outbox.InsertSessionTx(ctx, session, eventID, "trade.ledger.payout_settled", orderNo, map[string]any{
			"journal_no":      journalNo,
			"order_no":        orderNo,
			"merchant_id":     in.MerchantId,
			"currency":        currency,
			"outcome":         outcome,
			"sub_seq":         subSeq,
			"deduct_amount":   deductAmt.StringFixed(6),
			"merchant_fee":    feeAmt.StringFixed(6),
			"unfreeze_amount": unfreezeAmt.StringFixed(6),
			"trace_id":        in.TraceId,
		}); err != nil {
			return err
		}

		resp = pb.SettlePayoutResp{JournalNo: journalNo}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}
	return &resp, nil
}
