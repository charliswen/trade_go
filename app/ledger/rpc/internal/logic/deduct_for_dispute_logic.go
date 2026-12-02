package logic

import (
	"context"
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

// DeductForDisputeLogic 负责退款、预拒付、正式拒付及退款转争议的商户扣款，
// 支持在商户可用余额不足时按配置将缺口自动写入待补扣队列（t_ledger_pending_deduct）。
type DeductForDisputeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeductForDisputeLogic 创建退款/拒付扣款处理器。
func NewDeductForDisputeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeductForDisputeLogic {
	return &DeductForDisputeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeductForDispute 在单一本地事务内实扣可用余额、写入复式分录，并将不足缺口落入待补扣队列。
func (l *DeductForDisputeLogic) DeductForDispute(in *pb.DeductForDisputeReq) (*pb.DeductForDisputeResp, error) {
	bizNo := strings.TrimSpace(in.BizNo)
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if bizNo == "" || in.MerchantId == 0 || currency == "" || in.SourceType < 1 || in.SourceType > 7 {
		return nil, status.Error(codes.InvalidArgument, "valid source_type, biz_no, merchant_id and currency are required")
	}

	principalAmt := decimal.Zero
	var err error
	if strings.TrimSpace(in.Amount) != "" {
		if principalAmt, err = money.Parse(in.Amount); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid amount: %v", err)
		}
	}
	feeAmt := decimal.Zero
	if strings.TrimSpace(in.FeeAmount) != "" {
		if feeAmt, err = money.Parse(in.FeeAmount); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid fee_amount: %v", err)
		}
	}

	var resp pb.DeductForDisputeResp
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		mKey := accountKey{OwnerType: kernel.OwnerMerchant, OwnerID: int64(in.MerchantId), SubType: kernel.SubTypeMain, Currency: currency}
		cKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformClearing, Currency: currency}
		fKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformFee, Currency: currency}

		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{mKey, cKey, fKey})
		if err != nil {
			return err
		}
		merchantAcc := accounts[mKey]

		// 以 (DISPUTE_DEDUCT, biz_no, source_type) 作为全局幂等键，允许同一单据分项扣本金与争议费
		totalReq := money.RoundAmount(principalAmt.Add(feeAmt))
		journalNo, duplicate, err := insertJournalIdempotentTx(
			ctx, session, l.svcCtx.IDGen,
			kernel.BizDisputeDeduct, bizNo, uint32(in.SourceType),
			in.MerchantId, currency, totalReq, "退款/拒付扣款",
		)
		if err != nil {
			return err
		}
		if duplicate {
			resp = pb.DeductForDisputeResp{
				JournalNo:           journalNo,
				DeductedAmount:      decimal.Zero.StringFixed(6),
				PendingDeductAmount: decimal.Zero.StringFixed(6),
			}
			return nil
		}

		plan, err := kernel.PlanDisputeDeduct(kernel.DisputeDeductInput{
			BizNo:              bizNo,
			Currency:           currency,
			PrincipalAmount:    principalAmt,
			FeeAmount:          feeAmt,
			AllowPendingDeduct: in.AllowPendingDeduct,
			MerchantAccount:    merchantAcc,
			ClearingAccount:    accounts[cKey],
			FeeAccount:         accounts[fKey],
		})
		if err != nil {
			return err
		}

		if len(plan.Entries) > 0 {
			if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
				return err
			}
		}

		var deductNo string
		if plan.PendingShortfall.GreaterThan(decimal.Zero) {
			deductNo = l.svcCtx.IDGen.Next("PD")
			if _, err := session.ExecCtx(ctx,
				`INSERT INTO t_ledger_pending_deduct
					(deduct_no, account_id, merchant_id, currency, source_type, biz_no,
					 total_amount, deducted_amount, remain_amount, status, last_journal_no, last_fail_reason)
				 VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, 1, ?, '可用余额不足，转入待补扣队列')`,
				deductNo, merchantAcc.ID, in.MerchantId, currency, in.SourceType, bizNo,
				plan.PendingShortfall.StringFixed(6), plan.PendingShortfall.StringFixed(6), journalNo,
			); err != nil {
				return err
			}
		}

		policy, err := loadPolicyTx(ctx, session, merchantAcc.ID)
		if err != nil {
			return err
		}
		if err := maybeEmitLowBalanceOutboxTx(ctx, session, l.svcCtx.IDGen, plan.AfterMerchant, policy, bizNo); err != nil {
			return err
		}

		eventID := l.svcCtx.IDGen.Next("EV")
		if err := outbox.InsertSessionTx(ctx, session, eventID, "trade.ledger.dispute_deducted", bizNo, map[string]any{
			"journal_no":            journalNo,
			"biz_no":                bizNo,
			"source_type":           in.SourceType,
			"merchant_id":           in.MerchantId,
			"currency":              currency,
			"deducted_amount":       plan.DeductedTotal.StringFixed(6),
			"pending_deduct_amount": plan.PendingShortfall.StringFixed(6),
			"pending_deduct_no":     deductNo,
			"trace_id":              in.TraceId,
		}); err != nil {
			return err
		}

		resp = pb.DeductForDisputeResp{
			JournalNo:           journalNo,
			DeductedAmount:      plan.DeductedTotal.StringFixed(6),
			PendingDeductAmount: plan.PendingShortfall.StringFixed(6),
			PendingDeductNo:     deductNo,
		}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}
	return &resp, nil
}
