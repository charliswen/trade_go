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

// ReverseDisputeDeductLogic 负责正式拒付胜诉或撤销后的强幂等反向退还商户本金与取消未补扣欠款。
type ReverseDisputeDeductLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewReverseDisputeDeductLogic 创建拒付胜诉/撤销反向退还处理器。
func NewReverseDisputeDeductLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReverseDisputeDeductLogic {
	return &ReverseDisputeDeductLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ReverseDisputeDeduct 在单一本地事务内完成：按幂等键退还已扣本金（PLATFORM_CLEARING -> 商户可用余额），
// 并同步作废关联的未结清待补扣单（status=5），确保拒付胜诉/撤销资金闭环且可安全重放。
func (l *ReverseDisputeDeductLogic) ReverseDisputeDeduct(in *pb.ReverseDisputeDeductReq) (*pb.ReverseDisputeDeductResp, error) {
	bizNo := strings.TrimSpace(in.BizNo)
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if bizNo == "" || in.MerchantId == 0 || currency == "" {
		return nil, status.Error(codes.InvalidArgument, "biz_no, merchant_id and currency are required")
	}

	principalAmt := decimal.Zero
	if strings.TrimSpace(in.PrincipalAmount) != "" {
		v, err := money.Parse(in.PrincipalAmount)
		if err != nil || v.IsNegative() {
			return nil, status.Errorf(codes.InvalidArgument, "invalid principal_amount: %q", in.PrincipalAmount)
		}
		principalAmt = money.RoundAmount(v)
	}
	cancelDeductNo := strings.TrimSpace(in.CancelPendingDeductNo)
	if !principalAmt.IsPositive() && cancelDeductNo == "" {
		return nil, status.Error(codes.InvalidArgument, "principal_amount or cancel_pending_deduct_no is required")
	}

	var resp pb.ReverseDisputeDeductResp
	var mutatedAccID uint64
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		mKey := accountKey{OwnerType: kernel.OwnerMerchant, OwnerID: int64(in.MerchantId), SubType: kernel.SubTypeMain, Currency: currency}
		cKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformClearing, Currency: currency}

		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{mKey, cKey})
		if err != nil {
			return err
		}
		merchantAcc := accounts[mKey]
		clearingAcc := accounts[cKey]
		mutatedAccID = uint64(merchantAcc.ID)

		remark := strings.TrimSpace(in.Remark)
		if remark == "" {
			remark = "拒付胜诉/撤销反向退还本金"
		}

		journalNo, duplicate, err := insertOpsJournalIdempotentTx(
			ctx, session, l.svcCtx.IDGen,
			kernel.BizDisputeReverse, bizNo, 1,
			in.MerchantId, currency, principalAmt,
			2, in.OperatorId, remark,
		)
		if err != nil {
			return err
		}
		if duplicate {
			var refunded decimal.Decimal
			var amts []decimal.Decimal
			if qErr := session.QueryRowsCtx(ctx, &amts,
				`SELECT amount FROM t_ledger_entry
				  WHERE journal_no = ? AND account_id = ? AND pool_type = ? AND direction = ?`,
				journalNo, merchantAcc.ID, kernel.PoolAvailable, kernel.DirCredit,
			); qErr == nil {
				for _, a := range amts {
					refunded = money.RoundAmount(refunded.Add(a))
				}
			}
			resp = pb.ReverseDisputeDeductResp{
				JournalNo:             journalNo,
				RefundedAmount:        refunded.StringFixed(6),
				CanceledPendingAmount: decimal.Zero.StringFixed(6),
			}
			return nil
		}

		refundedTotal := decimal.Zero
		if principalAmt.IsPositive() {
			plan, err := kernel.PlanDisputeReverse(kernel.DisputeReverseInput{
				BizNo:           bizNo,
				PrincipalAmount: principalAmt,
				MerchantAccount: merchantAcc,
				ClearingAccount: clearingAcc,
			})
			if err != nil {
				return err
			}
			if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
				return err
			}
			refundedTotal = principalAmt
		}

		canceledPending := decimal.Zero
		if cancelDeductNo != "" {
			var pdRow struct {
				ID           int64           `db:"id"`
				RemainAmount decimal.Decimal `db:"remain_amount"`
				Status       int64           `db:"status"`
			}
			err := session.QueryRowCtx(ctx, &pdRow,
				`SELECT id, remain_amount, status
				   FROM t_ledger_pending_deduct
				  WHERE deduct_no = ? AND account_id = ?
				    FOR UPDATE`, cancelDeductNo, merchantAcc.ID,
			)
			if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, sqlx.ErrNotFound) {
				return err
			}
			if err == nil && (pdRow.Status == 1 || pdRow.Status == 3) && pdRow.RemainAmount.IsPositive() {
				canceledPending = pdRow.RemainAmount
				now := time.Now().UTC()
				if _, err := session.ExecCtx(ctx,
					`UPDATE t_ledger_pending_deduct
					    SET remain_amount   = 0,
					        status          = 5,
					        last_journal_no = ?,
					        last_fail_reason = ?,
					        deducted_at     = COALESCE(deducted_at, ?)
					  WHERE id = ?`,
					journalNo, "拒付胜诉/撤销作废剩余待补扣", now, pdRow.ID,
				); err != nil {
					return err
				}
			}
		}

		if err := outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.dispute_reversed", bizNo, map[string]any{
			"journal_no":              journalNo,
			"biz_no":                  bizNo,
			"merchant_id":             in.MerchantId,
			"currency":                currency,
			"refunded_amount":         refundedTotal.StringFixed(6),
			"canceled_pending_amount": canceledPending.StringFixed(6),
			"operator_id":             in.OperatorId,
			"trace_id":                in.TraceId,
		}); err != nil {
			return err
		}

		resp = pb.ReverseDisputeDeductResp{
			JournalNo:             journalNo,
			RefundedAmount:        refundedTotal.StringFixed(6),
			CanceledPendingAmount: canceledPending.StringFixed(6),
		}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}
	if mutatedAccID > 0 {
		if acc, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, mutatedAccID); err == nil {
			_ = l.svcCtx.AccountModel.EvictCache(l.ctx, acc)
		}
	}
	return &resp, nil
}
