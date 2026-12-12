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

// CompleteWithdrawOrderLogic 负责财务上传转账凭证与链上 Hash，并完成冻结资金实扣与手续费拆分入账。
type CompleteWithdrawOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCompleteWithdrawOrderLogic 创建提现打款确认处理器。
func NewCompleteWithdrawOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CompleteWithdrawOrderLogic {
	return &CompleteWithdrawOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CompleteWithdrawOrder 校验审核通过状态与打款回单证据，原子实扣冻结池、拆分平台手续费收入并推送完成事件。
func (l *CompleteWithdrawOrderLogic) CompleteWithdrawOrder(in *pb.CompleteWithdrawOrderReq) (*pb.CompleteWithdrawOrderResp, error) {
	withdrawNo := strings.TrimSpace(in.WithdrawNo)
	if withdrawNo == "" {
		return nil, status.Error(codes.InvalidArgument, "withdraw_no is required")
	}
	if in.PayerId == 0 {
		return nil, status.Error(codes.InvalidArgument, "payer_id is required")
	}
	txHash := strings.TrimSpace(in.TxHash)
	voucher := strings.TrimSpace(in.TransferVoucher)
	if txHash == "" && voucher == "" {
		return nil, status.Error(codes.InvalidArgument, "tx_hash or transfer_voucher is required")
	}

	var cachedOrder *model.TLedgerWithdrawOrder
	var completedAccID uint64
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

		if order.Status == 3 {
			return nil
		}
		if order.Status != 2 {
			return status.Errorf(codes.FailedPrecondition, "withdraw order %s must be approved (status=2) before completing, current=%d", withdrawNo, order.Status)
		}

		// 强制两段式双人复核（审付分离）：打款核销人严禁与初审人或后台发起人为同一账号
		if order.ReviewerId > 0 {
			if err := kernel.ValidateMakerChecker(uint64(order.ReviewerId), in.PayerId); err != nil {
				return err
			}
		}
		if order.SourceChannel == 2 && order.ApplicantId > 0 {
			if err := kernel.ValidateMakerChecker(uint64(order.ApplicantId), in.PayerId); err != nil {
				return err
			}
		}

		mKey, err := findAccountKeyTx(ctx, session, uint64(order.AccountId))
		if err != nil {
			return err
		}
		cKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformClearing, Currency: order.Currency}
		fKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformFee, Currency: order.Currency}
		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{mKey, cKey, fKey})
		if err != nil {
			return err
		}
		merchantAcc := accounts[mKey]
		completedAccID = uint64(merchantAcc.ID)

		journalNo, duplicate, err := insertOpsJournalIdempotentTx(
			ctx, session, l.svcCtx.IDGen,
			kernel.BizWithdrawComplete, withdrawNo, 1,
			uint64(order.MerchantId), order.Currency, order.ApplyAmount,
			2, in.PayerId, "商户提现打款完成实扣",
		)
		if err != nil {
			return err
		}
		if !duplicate {
			plan, err := kernel.PlanWithdrawComplete(kernel.WithdrawCompleteInput{
				WithdrawNo:      withdrawNo,
				ApplyAmount:     order.ApplyAmount,
				FeeAmount:       order.FeeAmount,
				MerchantAccount: merchantAcc,
				ClearingAccount: accounts[cKey],
				FeeAccount:      accounts[fKey],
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
					    SET deducted_amount = freeze_amount,
					        remain_amount   = 0,
					        status          = ?
					  WHERE freeze_no = ?`,
					kernel.FreezeStatusAllDeducted, order.FreezeNo,
				); err != nil {
					return err
				}
			}
			if err := outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.withdraw_completed", withdrawNo, map[string]any{
				"withdraw_no":   withdrawNo,
				"journal_no":    journalNo,
				"merchant_id":   order.MerchantId,
				"currency":      order.Currency,
				"apply_amount":  order.ApplyAmount.StringFixed(money.DBAmountScale),
				"fee_amount":    order.FeeAmount.StringFixed(money.DBAmountScale),
				"payout_amount": order.PayoutAmount.StringFixed(money.DBAmountScale),
				"tx_hash":       txHash,
				"payer_id":      in.PayerId,
			}); err != nil {
				return err
			}
		}

		now := time.Now().UTC()
		remark := strings.TrimSpace(in.Remark)
		if remark == "" {
			remark = order.Remark
		}
		voucherVal := order.TransferVoucher
		if voucher != "" {
			voucherVal = sql.NullString{String: voucher, Valid: true}
		}
		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_withdraw_order
			    SET status = 3,
			        journal_no = ?,
			        transfer_voucher = ?,
			        tx_hash = ?,
			        payer_id = ?,
			        completed_at = ?,
			        remark = ?
			  WHERE id = ?`,
			journalNo, voucherVal, txHash, in.PayerId, now, remark, order.Id,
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
	if completedAccID > 0 {
		if acc, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, completedAccID); err == nil {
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
		return nil, status.Errorf(codes.Internal, "reload completed withdraw order: %v", err)
	}
	return &pb.CompleteWithdrawOrderResp{Order: toWithdrawOrderInfo(fresh)}, nil
}
