package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/dbx"
	"trade_go/pkg/outbox"
)

// UpdateAccountStatusLogic 负责变更托管账户风控与资金管控状态（正常 / 只进不出 / 全冻结 / 已销户）。
type UpdateAccountStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpdateAccountStatusLogic 创建账户状态管控处理器。
func NewUpdateAccountStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateAccountStatusLogic {
	return &UpdateAccountStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdateAccountStatus 校验状态流转合法性并原子更新 t_account.status，同时清理缓存与记录 Outbox 审计事件。
func (l *UpdateAccountStatusLogic) UpdateAccountStatus(in *pb.UpdateAccountStatusReq) (*pb.UpdateAccountStatusResp, error) {
	if in.AccountId == 0 {
		return nil, status.Error(codes.InvalidArgument, "account_id is required")
	}
	if err := kernel.ValidateAccountStatus(in.Status); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	existing, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, in.AccountId)
	if err != nil {
		return nil, err
	}
	// 已销户账户禁止再通过状态接口重新激活，保障财务关账不可逆
	if existing.Status == kernel.AccountStatusClosed && int64(in.Status) != kernel.AccountStatusClosed {
		return nil, status.Error(codes.FailedPrecondition, "closed account cannot be reopened")
	}

	if existing.Status != int64(in.Status) {
		err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
			// 在事务内行锁复核最新余额，销户前强校验六池全部归零且无未结清待补扣欠款
			var locked accountRow
			if qErr := session.QueryRowCtx(ctx, &locked,
				`SELECT id, account_no, owner_type, owner_id, account_sub_type, currency,
				        available_balance, pending_balance, frozen_balance,
				        rolling_reserve_balance, fixed_reserve_balance, advance_balance, status
				   FROM t_account
				  WHERE id = ?
				    FOR UPDATE`, existing.Id,
			); qErr != nil {
				return qErr
			}
			if locked.Status == kernel.AccountStatusClosed && int64(in.Status) != kernel.AccountStatusClosed {
				return kernel.ErrAccountRestricted
			}
			if int64(in.Status) == kernel.AccountStatusClosed {
				if !locked.AvailableBalance.IsZero() ||
					!locked.PendingBalance.IsZero() ||
					!locked.FrozenBalance.IsZero() ||
					!locked.RollingReserveBalance.IsZero() ||
					!locked.FixedReserveBalance.IsZero() ||
					!locked.AdvanceBalance.IsZero() {
					return kernel.ErrAccountHasBalance
				}
				var openDeductCnt int64
				if dErr := session.QueryRowCtx(ctx, &openDeductCnt,
					`SELECT COUNT(1)
					   FROM t_ledger_pending_deduct
					  WHERE account_id = ? AND status IN (1, 3) AND remain_amount > 0`,
					locked.ID,
				); dErr != nil {
					return dErr
				}
				if openDeductCnt > 0 {
					return kernel.ErrAccountHasBalance
				}
			}

			res, execErr := session.ExecCtx(ctx,
				`UPDATE t_account SET status = ?, version = version + 1 WHERE id = ? AND status = ?`,
				in.Status, locked.ID, locked.Status,
			)
			if execErr != nil {
				return execErr
			}
			if err := dbx.RequireRowsAffected(res, 1, kernel.ErrAccountRestricted); err != nil {
				return err
			}
			return outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.account_status_changed", existing.AccountNo, map[string]any{
				"account_id":  existing.Id,
				"account_no":  existing.AccountNo,
				"from_status": locked.Status,
				"to_status":   in.Status,
				"operator_id": in.OperatorId,
				"remark":      strings.TrimSpace(in.Remark),
			})
		})
		if err != nil {
			return nil, mapKernelErr(err)
		}
		_ = l.svcCtx.AccountModel.EvictCache(l.ctx, existing)
	}

	updated, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, in.AccountId)
	if err != nil {
		return nil, err
	}
	return &pb.UpdateAccountStatusResp{Account: toAccountInfoFromModel(updated)}, nil
}
