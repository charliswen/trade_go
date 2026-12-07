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
	"trade_go/pkg/outbox"
)

// ReviewDepositOrderLogic 负责财务审核商户内充单：通过则原子入可用余额并写复式分录，驳回或取消则留痕终结。
type ReviewDepositOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewReviewDepositOrderLogic 创建商户内充审核处理器。
func NewReviewDepositOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReviewDepositOrderLogic {
	return &ReviewDepositOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ReviewDepositOrder 按 action(1:通过并入账; 2:驳回; 3:取消) 幂等推进内充单并清除缓存。
func (l *ReviewDepositOrderLogic) ReviewDepositOrder(in *pb.ReviewDepositOrderReq) (*pb.ReviewDepositOrderResp, error) {
	depositNo := strings.TrimSpace(in.DepositNo)
	if depositNo == "" {
		return nil, status.Error(codes.InvalidArgument, "deposit_no is required")
	}
	if in.Action < 1 || in.Action > 3 {
		return nil, status.Error(codes.InvalidArgument, "action must be 1(approve), 2(reject), or 3(cancel)")
	}
	if in.ReviewerId == 0 {
		return nil, status.Error(codes.InvalidArgument, "reviewer_id is required")
	}
	rejectReason := strings.TrimSpace(in.RejectReason)
	if in.Action == 2 && rejectReason == "" {
		return nil, status.Error(codes.InvalidArgument, "reject_reason is required when rejecting deposit")
	}

	var cachedOrder *model.TLedgerDepositOrder
	var creditedAccountID uint64
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		var order model.TLedgerDepositOrder
		err := session.QueryRowCtx(ctx, &order,
			`SELECT id, deposit_no, account_id, merchant_id, merchant_no, origin_currency, origin_amount,
			        target_currency, fx_rate, credit_amount, merchant_voucher, platform_voucher,
			        status, source_channel, ext_request_id, journal_no, reject_reason,
			        applicant_id, reviewer_id, reviewed_at, completed_at, remark, created_at, updated_at
			   FROM t_ledger_deposit_order
			  WHERE deposit_no = ?
			    FOR UPDATE`, depositNo)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
				return status.Errorf(codes.NotFound, "deposit order %s not found", depositNo)
			}
			return err
		}
		cachedOrder = &order

		targetStatus := int64(in.Action + 1) // 1->2(已入账), 2->3(已驳回), 3->4(已取消)
		if order.Status != 1 {
			if order.Status == targetStatus {
				return nil
			}
			return status.Errorf(codes.FailedPrecondition, "deposit order %s already in status %d", depositNo, order.Status)
		}

		now := time.Now().UTC()
		remark := strings.TrimSpace(in.Remark)
		if remark == "" {
			remark = order.Remark
		}

		if in.Action == 1 {
			mKey := accountKey{OwnerType: kernel.OwnerMerchant, OwnerID: order.MerchantId, SubType: kernel.SubTypeMain, Currency: order.TargetCurrency}
			cKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformClearing, Currency: order.TargetCurrency}
			accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{mKey, cKey})
			if err != nil {
				return err
			}
			merchantAcc := accounts[mKey]
			clearingAcc := accounts[cKey]

			journalNo, duplicate, err := insertOpsJournalIdempotentTx(
				ctx, session, l.svcCtx.IDGen,
				kernel.BizDepositCredit, depositNo, 1,
				uint64(order.MerchantId), order.TargetCurrency, order.CreditAmount,
				2, in.ReviewerId, "商户内充审核通过入账",
			)
			if err != nil {
				return err
			}
			if !duplicate {
				plan, err := kernel.PlanDepositCredit(kernel.DepositCreditInput{
					DepositNo:       depositNo,
					CreditAmount:    order.CreditAmount,
					MerchantAccount: merchantAcc,
					ClearingAccount: clearingAcc,
				})
				if err != nil {
					return err
				}
				if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
					return err
				}
				if err := outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.deposit_completed", depositNo, map[string]any{
					"deposit_no":      depositNo,
					"journal_no":      journalNo,
					"merchant_id":     order.MerchantId,
					"target_currency": order.TargetCurrency,
					"credit_amount":   order.CreditAmount.StringFixed(6),
					"reviewer_id":     in.ReviewerId,
				}); err != nil {
					return err
				}
			}

			platformVoucher := order.PlatformVoucher
			if v := strings.TrimSpace(in.PlatformVoucher); v != "" {
				platformVoucher = sql.NullString{String: v, Valid: true}
			}
			if _, err := session.ExecCtx(ctx,
				`UPDATE t_ledger_deposit_order
				    SET status = 2,
				        journal_no = ?,
				        platform_voucher = ?,
				        reviewer_id = ?,
				        reviewed_at = ?,
				        completed_at = ?,
				        remark = ?
				  WHERE id = ?`,
				journalNo, platformVoucher, in.ReviewerId, now, now, remark, order.Id,
			); err != nil {
				return err
			}
			creditedAccountID = uint64(merchantAcc.ID)
			return nil
		}

		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_deposit_order
			    SET status = ?,
			        reject_reason = ?,
			        reviewer_id = ?,
			        reviewed_at = ?,
			        remark = ?
			  WHERE id = ?`,
			targetStatus, rejectReason, in.ReviewerId, now, remark, order.Id,
		); err != nil {
			return err
		}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	if cachedOrder != nil {
		_ = l.svcCtx.DepositOrderModel.EvictCache(l.ctx, cachedOrder)
	}
	if creditedAccountID > 0 {
		if acc, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, creditedAccountID); err == nil {
			_ = l.svcCtx.AccountModel.EvictCache(l.ctx, acc)
		}
	}

	fresh, err := l.svcCtx.DepositOrderModel.FindOneByDepositNo(l.ctx, depositNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload reviewed deposit order: %v", err)
	}
	return &pb.ReviewDepositOrderResp{Order: toDepositOrderInfo(fresh)}, nil
}
