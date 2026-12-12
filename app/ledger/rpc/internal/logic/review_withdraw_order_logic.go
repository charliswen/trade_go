package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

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

// ReviewWithdrawOrderLogic 负责运营初审商户提现单：通过进入待打款并支持复核汇率与手续费；拒绝则全额解冻退回可用余额。
type ReviewWithdrawOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewReviewWithdrawOrderLogic 创建商户提现审核处理器。
func NewReviewWithdrawOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReviewWithdrawOrderLogic {
	return &ReviewWithdrawOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ReviewWithdrawOrder 审批提现单（approved=true 推进至 status=2 待打款，approved=false 解冻冻结池并置 status=4）。
func (l *ReviewWithdrawOrderLogic) ReviewWithdrawOrder(in *pb.ReviewWithdrawOrderReq) (*pb.ReviewWithdrawOrderResp, error) {
	withdrawNo := strings.TrimSpace(in.WithdrawNo)
	if withdrawNo == "" {
		return nil, status.Error(codes.InvalidArgument, "withdraw_no is required")
	}
	if in.ReviewerId == 0 {
		return nil, status.Error(codes.InvalidArgument, "reviewer_id is required")
	}
	rejectReason := strings.TrimSpace(in.RejectReason)
	if !in.Approved && rejectReason == "" {
		return nil, status.Error(codes.InvalidArgument, "reject_reason is required when rejecting withdraw")
	}

	overrideFx, hasOverrideFx, err := parseOptionalNonNegDecimal(in.FxRate, "fx_rate", money.DBRateScale)
	if err != nil {
		return nil, err
	}
	overrideFee, hasOverrideFee, err := parseOptionalNonNegDecimal(in.FeeAmount, "fee_amount", money.DBAmountScale)
	if err != nil {
		return nil, err
	}
	if hasOverrideFx && !overrideFx.IsPositive() {
		return nil, status.Error(codes.InvalidArgument, "fx_rate must be positive")
	}

	var cachedOrder *model.TLedgerWithdrawOrder
	var unfreezeAccID uint64
	var freezeNoToEvict string
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		var order model.TLedgerWithdrawOrder
		err := session.QueryRowCtx(ctx, &order,
			`SELECT id, withdraw_no, account_id, merchant_id, merchant_no, currency,
			        apply_amount, fee_amount, payout_currency, base_fx_rate, fx_markup_rate,
			        fx_rate, payout_amount, wallet_address, wallet_network, is_first_test,
			        source_channel, ext_request_id, status, freeze_no, journal_no, transfer_voucher, tx_hash,
			        reject_reason, applicant_id, reviewer_id, reviewed_at, payer_id,
			        completed_at, remark, created_at, updated_at
			   FROM t_ledger_withdraw_order
			  WHERE withdraw_no = ?
			    FOR UPDATE`, withdrawNo)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
				return status.Errorf(codes.NotFound, "withdraw order %s not found", withdrawNo)
			}
			return err
		}
		cachedOrder = &order

		targetStatus := int64(4)
		if in.Approved {
			targetStatus = 2
		}
		if order.Status != 1 {
			if order.Status == targetStatus {
				return nil
			}
			return status.Errorf(codes.FailedPrecondition, "withdraw order %s already in status %d", withdrawNo, order.Status)
		}

		// 强制 Maker-Checker 职责分离：后台代客发起的提现单，初审人严禁与发起人为同一账号
		if order.SourceChannel == 2 && order.ApplicantId > 0 {
			if err := kernel.ValidateMakerChecker(uint64(order.ApplicantId), in.ReviewerId); err != nil {
				return err
			}
		}

		now := time.Now().UTC()
		remark := strings.TrimSpace(in.Remark)
		if remark == "" {
			remark = order.Remark
		}

		if in.Approved {
			feeAmt := order.FeeAmount
			fxRate := order.FxRate
			payoutAmt := order.PayoutAmount
			if hasOverrideFx || hasOverrideFee {
				usedFee := feeAmt
				if hasOverrideFee {
					usedFee = overrideFee
				}
				usedFx := fxRate
				if hasOverrideFx {
					usedFx = overrideFx
				}
				quote, qErr := kernel.CalcWithdrawQuote(kernel.WithdrawQuoteInput{
					Currency:       order.Currency,
					PayoutCurrency: order.PayoutCurrency,
					ApplyAmount:    order.ApplyAmount,
					BaseFxRate:     order.BaseFxRate,
					FxMarkupRate:   order.FxMarkupRate,
					OverrideFxRate: usedFx,
					OverrideFee:    usedFee,
					HasOverrideFee: true,
				})
				if qErr != nil {
					return qErr
				}
				feeAmt = quote.FeeAmount
				fxRate = quote.ExecRate
				payoutAmt = quote.PayoutAmount
			}

			if _, err := session.ExecCtx(ctx,
				`UPDATE t_ledger_withdraw_order
				    SET status = 2,
				        fee_amount = ?,
				        fx_rate = ?,
				        payout_amount = ?,
				        reviewer_id = ?,
				        reviewed_at = ?,
				        remark = ?
				  WHERE id = ?`,
				feeAmt.StringFixed(money.DBAmountScale),
				fxRate.StringFixed(money.DBRateScale),
				payoutAmt.StringFixed(money.DBAmountScale),
				in.ReviewerId, now, remark, order.Id,
			); err != nil {
				return err
			}
			return nil
		}

		// 驳回路径：解冻业务冻结池退回可用余额
		mKey, err := findAccountKeyTx(ctx, session, uint64(order.AccountId))
		if err != nil {
			return err
		}
		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{mKey})
		if err != nil {
			return err
		}
		merchantAcc := accounts[mKey]
		unfreezeAccID = uint64(merchantAcc.ID)

		journalNo, duplicate, err := insertOpsJournalIdempotentTx(
			ctx, session, l.svcCtx.IDGen,
			kernel.BizWithdrawUnfreeze, withdrawNo, 1,
			uint64(order.MerchantId), order.Currency, order.ApplyAmount,
			2, in.ReviewerId, "提现审批驳回解冻资金",
		)
		if err != nil {
			return err
		}
		if !duplicate {
			plan, err := kernel.PlanWithdrawUnfreeze(kernel.WithdrawUnfreezeInput{
				WithdrawNo:      withdrawNo,
				UnfreezeAmount:  order.ApplyAmount,
				MerchantAccount: merchantAcc,
			})
			if err != nil {
				return err
			}
			if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
				return err
			}
			if order.FreezeNo != "" {
				freezeNoToEvict = order.FreezeNo
				if _, err := session.ExecCtx(ctx,
					`UPDATE t_ledger_freeze_record
					    SET unfrozen_amount = freeze_amount,
					        remain_amount   = 0,
					        status          = ?
					  WHERE freeze_no = ?`,
					kernel.FreezeStatusAllUnfrozen, order.FreezeNo,
				); err != nil {
					return err
				}
			}
			if err := outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.withdraw_rejected", withdrawNo, map[string]any{
				"withdraw_no":   withdrawNo,
				"journal_no":    journalNo,
				"merchant_id":   order.MerchantId,
				"currency":      order.Currency,
				"apply_amount":  order.ApplyAmount.StringFixed(money.DBAmountScale),
				"reject_reason": rejectReason,
				"reviewer_id":   in.ReviewerId,
			}); err != nil {
				return err
			}
		}

		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_withdraw_order
			    SET status = 4,
			        journal_no = ?,
			        reject_reason = ?,
			        reviewer_id = ?,
			        reviewed_at = ?,
			        remark = ?
			  WHERE id = ?`,
			journalNo, rejectReason, in.ReviewerId, now, remark, order.Id,
		); err != nil {
			return err
		}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	if cachedOrder != nil {
		_ = l.svcCtx.WithdrawOrderModel.EvictCache(l.ctx, cachedOrder)
	}
	if unfreezeAccID > 0 {
		if acc, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, unfreezeAccID); err == nil {
			_ = l.svcCtx.AccountModel.EvictCache(l.ctx, acc)
		}
	}
	if freezeNoToEvict != "" {
		if fz, err := l.svcCtx.FreezeModel.FindOneByFreezeNo(l.ctx, freezeNoToEvict); err == nil {
			_ = l.svcCtx.FreezeModel.EvictCache(l.ctx, fz)
		}
	}

	fresh, err := l.svcCtx.WithdrawOrderModel.FindOneByWithdrawNo(l.ctx, withdrawNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload reviewed withdraw order: %v", err)
	}
	return &pb.ReviewWithdrawOrderResp{Order: toWithdrawOrderInfo(fresh)}, nil
}
