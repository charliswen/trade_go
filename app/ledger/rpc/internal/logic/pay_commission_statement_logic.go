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
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/money"
	"trade_go/pkg/outbox"
)

// PayCommissionStatementLogic 执行周期返佣结算单发放：托管余额模式实时记账，线下/USDT 模式核验凭证完结。
type PayCommissionStatementLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewPayCommissionStatementLogic 创建返佣结算单发放处理器。
func NewPayCommissionStatementLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PayCommissionStatementLogic {
	return &PayCommissionStatementLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// PayCommissionStatement 按 payout_mode(1:入托管可用余额; 2:财务线下/USDT打款) 完成返佣发放入账并核销分润明细。
func (l *PayCommissionStatementLogic) PayCommissionStatement(in *pb.PayCommissionStatementReq) (*pb.PayCommissionStatementResp, error) {
	statementNo := strings.TrimSpace(in.StatementNo)
	if statementNo == "" {
		return nil, status.Error(codes.InvalidArgument, "statement_no is required")
	}
	if in.PaidBy == 0 {
		return nil, status.Error(codes.InvalidArgument, "paid_by is required")
	}

	reqPayoutCcy := strings.ToUpper(strings.TrimSpace(in.PayoutCurrency))
	reqVoucher := strings.TrimSpace(in.VoucherUrl)
	reqRemark := strings.TrimSpace(in.Remark)
	reqRate, hasRate, err := parseOptionalNonNegDecimal(in.FxRate, "fx_rate", money.DBRateScale)
	if err != nil {
		return nil, err
	}
	if hasRate && !reqRate.IsPositive() {
		return nil, status.Error(codes.InvalidArgument, "fx_rate must be positive when specified")
	}

	var cachedStmt *model.TLedgerCommissionStatement
	var mutatedAccIDs []uint64
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		var stmt model.TLedgerCommissionStatement
		err := session.QueryRowCtx(ctx, &stmt,
			`SELECT id, statement_no, plan_id, beneficiary_type, beneficiary_id, settle_cycle,
			        period_key, period_start_at, period_end_at, currency, trade_count, clawback_count,
			        carry_over_in_amount, gross_comm_amount, clawback_amount, manual_adjust_amount,
			        net_payable_amount, min_payout_threshold, carry_over_out_amount, payout_mode,
			        payout_currency, fx_rate, payout_amount, payout_target_info, voucher_url, journal_no,
			        status, reviewer_id, reviewed_at, paid_by, paid_at, remark, created_at, updated_at
			   FROM t_ledger_commission_statement
			  WHERE statement_no = ?
			    FOR UPDATE`, statementNo,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
				return status.Errorf(codes.NotFound, "commission statement %s not found", statementNo)
			}
			return err
		}
		cachedStmt = &stmt

		if stmt.Status == kernel.StatementStatusPaid {
			return nil
		}
		if stmt.Status != kernel.StatementStatusApproved {
			return status.Errorf(codes.FailedPrecondition, "commission statement %s must be approved (status=2) before payout, current=%d", statementNo, stmt.Status)
		}
		// 强制返佣审发分离（Maker-Checker）：打款/发放人严禁与结算单审核人为同一账号
		if stmt.ReviewerId > 0 {
			if err := kernel.ValidateMakerChecker(uint64(stmt.ReviewerId), in.PaidBy); err != nil {
				return err
			}
		}
		if !stmt.NetPayableAmount.IsPositive() {
			return status.Errorf(codes.FailedPrecondition, "commission statement %s net_payable_amount=%s must be positive", statementNo, stmt.NetPayableAmount)
		}

		now := time.Now().UTC()
		finalRemark := reqRemark
		if finalRemark == "" {
			finalRemark = stmt.Remark
		}
		journalNo := stmt.JournalNo
		voucherURL := stmt.VoucherUrl
		payoutCcy := stmt.PayoutCurrency
		if payoutCcy == "" {
			payoutCcy = stmt.Currency
		}
		fxRate := stmt.FxRate
		payoutAmt := stmt.NetPayableAmount

		if stmt.PayoutMode == 1 {
			ownerType, err := beneficiaryToOwnerType(stmt.BeneficiaryType)
			if err != nil {
				return err
			}
			bKey := accountKey{OwnerType: ownerType, OwnerID: stmt.BeneficiaryId, SubType: kernel.SubTypeMain, Currency: stmt.Currency}
			pKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformCommPayable, Currency: stmt.Currency}
			accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{bKey, pKey})
			if err != nil {
				return err
			}
			beneficiaryAcc := accounts[bKey]
			payableAcc := accounts[pKey]

			jNo, duplicate, err := insertOpsJournalIdempotentTx(
				ctx, session, l.svcCtx.IDGen,
				kernel.BizCommissionPayout, statementNo, 1,
				uint64(stmt.BeneficiaryId), stmt.Currency, stmt.NetPayableAmount,
				2, in.PaidBy, "返佣周期结算单发放入托管可用余额",
			)
			if err != nil {
				return err
			}
			journalNo = jNo

			if !duplicate {
				plan, err := kernel.PlanCommissionPayout(kernel.CommissionPayoutInput{
					StatementNo:        statementNo,
					PayoutAmount:       stmt.NetPayableAmount,
					BeneficiaryAccount: beneficiaryAcc,
					CommPayableAccount: payableAcc,
				})
				if err != nil {
					return err
				}
				if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
					return err
				}
				if err := outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.commission_paid", statementNo, map[string]any{
					"statement_no":     statementNo,
					"journal_no":       journalNo,
					"beneficiary_type": stmt.BeneficiaryType,
					"beneficiary_id":   stmt.BeneficiaryId,
					"currency":         stmt.Currency,
					"payout_amount":    stmt.NetPayableAmount.StringFixed(money.DBAmountScale),
					"paid_by":          in.PaidBy,
				}); err != nil {
					return err
				}
			}
			fxRate = decimal.NewFromInt(1).Round(money.DBRateScale)
			payoutCcy = stmt.Currency
			payoutAmt = stmt.NetPayableAmount
			mutatedAccIDs = []uint64{uint64(beneficiaryAcc.ID), uint64(payableAcc.ID)}
		} else {
			if reqVoucher == "" {
				return status.Error(codes.InvalidArgument, "voucher_url is required for offline/USDT commission payout")
			}
			voucherURL = reqVoucher
			if reqPayoutCcy != "" {
				payoutCcy = reqPayoutCcy
			}
			if hasRate {
				fxRate = reqRate
			} else if !fxRate.IsPositive() {
				fxRate = decimal.NewFromInt(1).Round(money.DBRateScale)
			}
			payoutAmt = money.RoundAmount(stmt.NetPayableAmount.Mul(fxRate))
		}

		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_commission_statement
			    SET payout_currency = ?,
			        fx_rate = ?,
			        payout_amount = ?,
			        voucher_url = ?,
			        journal_no = ?,
			        status = ?,
			        paid_by = ?,
			        paid_at = ?,
			        remark = ?
			  WHERE id = ?`,
			payoutCcy, fxRate, payoutAmt, voucherURL, journalNo,
			kernel.StatementStatusPaid, in.PaidBy, now, finalRemark, stmt.Id,
		); err != nil {
			return err
		}

		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_commission
			    SET status = 3,
			        journal_no = ?,
			        settled_at = ?
			  WHERE statement_no = ? AND status = 2`,
			journalNo, now, statementNo,
		); err != nil {
			return err
		}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	if cachedStmt != nil {
		_ = l.svcCtx.StatementModel.EvictCache(l.ctx, cachedStmt)
	}
	for _, accID := range mutatedAccIDs {
		if acc, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, accID); err == nil {
			_ = l.svcCtx.AccountModel.EvictCache(l.ctx, acc)
		}
	}

	fresh, err := l.svcCtx.StatementModel.FindOneByStatementNo(l.ctx, statementNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload paid commission statement %s failed: %v", statementNo, err)
	}
	return &pb.PayCommissionStatementResp{Statement: commissionStatementToPB(fresh)}, nil
}
