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

// ReviewAdjustOrderLogic 负责复核人工调账单，强制执行 Maker-Checker 双人不同账号铁律（禁止自申自批）。
type ReviewAdjustOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewReviewAdjustOrderLogic 创建人工调账复核处理器。
func NewReviewAdjustOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReviewAdjustOrderLogic {
	return &ReviewAdjustOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ReviewAdjustOrder 按 action(1:通过并入账; 2:驳回; 3:发起人撤回) 执行严密校验与原子动账。
func (l *ReviewAdjustOrderLogic) ReviewAdjustOrder(in *pb.ReviewAdjustOrderReq) (*pb.ReviewAdjustOrderResp, error) {
	adjustNo := strings.TrimSpace(in.AdjustNo)
	if adjustNo == "" {
		return nil, status.Error(codes.InvalidArgument, "adjust_no is required")
	}
	if in.Action < 1 || in.Action > 3 {
		return nil, status.Error(codes.InvalidArgument, "action must be 1(approve), 2(reject), or 3(withdraw)")
	}
	if in.ReviewerId == 0 {
		return nil, status.Error(codes.InvalidArgument, "reviewer_id is required")
	}
	rejectReason := strings.TrimSpace(in.RejectReason)
	if in.Action == 2 && rejectReason == "" {
		return nil, status.Error(codes.InvalidArgument, "reject_reason is required when rejecting adjust order")
	}

	var cachedOrder *model.TLedgerAdjustOrder
	var mutatedAccID uint64
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		var order model.TLedgerAdjustOrder
		err := session.QueryRowCtx(ctx, &order,
			`SELECT id, adjust_no, account_id, owner_type, owner_id, currency, pool_type, direction,
			        adjust_type, amount, status, source_channel, ext_request_id, journal_no, reason,
			        attachments, applicant_id, reviewer_id, reviewed_at, reject_reason, created_at, updated_at
			   FROM t_ledger_adjust_order
			  WHERE adjust_no = ?
			    FOR UPDATE`, adjustNo)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
				return status.Errorf(codes.NotFound, "adjust order %s not found", adjustNo)
			}
			return err
		}
		cachedOrder = &order

		targetStatus := int64(in.Action + 1) // 1->2(已通过), 2->3(已驳回), 3->4(已撤回)
		if order.Status != 1 {
			if order.Status == targetStatus {
				return nil
			}
			return status.Errorf(codes.FailedPrecondition, "adjust order %s already in status %d", adjustNo, order.Status)
		}

		// 强制 Maker-Checker 隔离：通过与驳回绝不允许同账号操作；撤回仅允许原发起人操作
		if in.Action == 1 || in.Action == 2 {
			if err := kernel.ValidateMakerChecker(uint64(order.ApplicantId), in.ReviewerId); err != nil {
				return err
			}
		} else if uint64(order.ApplicantId) != in.ReviewerId {
			return status.Error(codes.PermissionDenied, "only original applicant can withdraw pending adjust order")
		}

		now := time.Now().UTC()
		if in.Action == 1 {
			if order.PoolType != kernel.PoolAvailable {
				return kernel.ErrSubLedgerPoolAdjustDeny
			}
			targetKey, err := findAccountKeyTx(ctx, session, uint64(order.AccountId))
			if err != nil {
				return err
			}
			cKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformClearing, Currency: order.Currency}
			aKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformAdvance, Currency: order.Currency}
			accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{targetKey, cKey, aKey})
			if err != nil {
				return err
			}
			targetAcc := accounts[targetKey]
			mutatedAccID = uint64(targetAcc.ID)

			journalNo, duplicate, err := insertOpsJournalIdempotentTx(
				ctx, session, l.svcCtx.IDGen,
				kernel.BizManualAdjust, adjustNo, 1,
				uint64(order.OwnerId), order.Currency, order.Amount,
				2, in.ReviewerId, "人工调账复核通过:"+order.Reason,
			)
			if err != nil {
				return err
			}
			if !duplicate {
				plan, err := kernel.PlanManualAdjust(kernel.ManualAdjustInput{
					AdjustNo:        adjustNo,
					PoolType:        order.PoolType,
					Direction:       order.Direction,
					Amount:          order.Amount,
					ApplicantID:     uint64(order.ApplicantId),
					ReviewerID:      in.ReviewerId,
					TargetAccount:   targetAcc,
					ClearingAccount: accounts[cKey],
					AdvanceAccount:  accounts[aKey],
				})
				if err != nil {
					return err
				}
				if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
					return err
				}
				if err := outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.adjust_approved", adjustNo, map[string]any{
					"adjust_no":    adjustNo,
					"journal_no":   journalNo,
					"account_id":   order.AccountId,
					"currency":     order.Currency,
					"pool_type":    order.PoolType,
					"direction":    order.Direction,
					"amount":       order.Amount.StringFixed(money.DBAmountScale),
					"applicant_id": order.ApplicantId,
					"reviewer_id":  in.ReviewerId,
				}); err != nil {
					return err
				}
			}

			if _, err := session.ExecCtx(ctx,
				`UPDATE t_ledger_adjust_order
				    SET status = 2,
				        journal_no = ?,
				        reviewer_id = ?,
				        reviewed_at = ?
				  WHERE id = ?`,
				journalNo, in.ReviewerId, now, order.Id,
			); err != nil {
				return err
			}
			return nil
		}

		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_adjust_order
			    SET status = ?,
			        reject_reason = ?,
			        reviewer_id = ?,
			        reviewed_at = ?
			  WHERE id = ?`,
			targetStatus, rejectReason, in.ReviewerId, now, order.Id,
		); err != nil {
			return err
		}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	if cachedOrder != nil {
		_ = l.svcCtx.AdjustOrderModel.EvictCache(l.ctx, cachedOrder)
	}
	if mutatedAccID > 0 {
		if acc, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, mutatedAccID); err == nil {
			_ = l.svcCtx.AccountModel.EvictCache(l.ctx, acc)
		}
	}

	fresh, err := l.svcCtx.AdjustOrderModel.FindOneByAdjustNo(l.ctx, adjustNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload reviewed adjust order: %v", err)
	}
	return &pb.ReviewAdjustOrderResp{Order: toAdjustOrderInfo(fresh)}, nil
}
