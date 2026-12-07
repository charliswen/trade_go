package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// UpsertAccountPolicyLogic 负责校验并持久化账户结算周期、保证金、预支与提现手续费策略。
type UpsertAccountPolicyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertAccountPolicyLogic 创建账户策略维护处理器。
func NewUpsertAccountPolicyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertAccountPolicyLogic {
	return &UpsertAccountPolicyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertAccountPolicy 校验策略合法性并按 account_id 唯一键执行新增或更新（同步清理行缓存）。
func (l *UpsertAccountPolicyLogic) UpsertAccountPolicy(in *pb.UpsertAccountPolicyReq) (*pb.UpsertAccountPolicyResp, error) {
	if in.AccountId == 0 {
		return nil, status.Error(codes.InvalidArgument, "account_id is required")
	}
	acc, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, in.AccountId)
	if err != nil {
		return nil, err
	}

	norm, err := kernel.ValidateAndNormalizeAccountPolicy(kernel.AccountPolicyInput{
		SettleCycleType:       in.SettleCycleType,
		SettleDays:            in.SettleDays,
		SettleTime:            in.SettleTime,
		SettleTimezone:        in.SettleTimezone,
		RollingReserveEnabled: in.RollingReserveEnabled,
		RollingReserveRate:    in.RollingReserveRate,
		RollingReserveDays:    in.RollingReserveDays,
		RollingReserveCap:     in.RollingReserveCap,
		FixedReserveTarget:    in.FixedReserveTarget,
		FixedReserveAutoFill:  in.FixedReserveAutoFill,
		AdvanceEnabled:        in.AdvanceEnabled,
		AdvanceLimit:          in.AdvanceLimit,
		AdvanceAutoRepay:      in.AdvanceAutoRepay,
		WarnBalance:           in.WarnBalance,
		WithdrawFeeType:       in.WithdrawFeeType,
		WithdrawFeeRate:       in.WithdrawFeeRate,
		WithdrawFeeFixed:      in.WithdrawFeeFixed,
		WithdrawFxMarkup:      in.WithdrawFxMarkup,
	})
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	remark := strings.TrimSpace(in.Remark)
	existing, err := l.svcCtx.AccountPolicyModel.FindOneByAccountId(l.ctx, acc.Id)
	if err != nil && !errors.Is(err, model.ErrNotFound) && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, sqlx.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "lookup account policy failed: %v", err)
	}

	if existing == nil {
		rec := &model.TAccountPolicy{
			AccountId:             acc.Id,
			OwnerType:             acc.OwnerType,
			OwnerId:               acc.OwnerId,
			Currency:              acc.Currency,
			SettleCycleType:       norm.SettleCycleType,
			SettleDays:            norm.SettleDays,
			SettleTime:            norm.SettleTime,
			SettleTimezone:        norm.SettleTimezone,
			RollingReserveEnabled: norm.RollingReserveEnabled,
			RollingReserveRate:    norm.RollingReserveRate,
			RollingReserveDays:    norm.RollingReserveDays,
			RollingReserveCap:     norm.RollingReserveCap,
			FixedReserveTarget:    norm.FixedReserveTarget,
			FixedReserveAutoFill:  norm.FixedReserveAutoFill,
			AdvanceEnabled:        norm.AdvanceEnabled,
			AdvanceLimit:          norm.AdvanceLimit,
			AdvanceAutoRepay:      norm.AdvanceAutoRepay,
			WarnBalance:           norm.WarnBalance,
			WithdrawFeeType:       norm.WithdrawFeeType,
			WithdrawFeeRate:       norm.WithdrawFeeRate,
			WithdrawFeeFixed:      norm.WithdrawFeeFixed,
			WithdrawFxMarkup:      norm.WithdrawFxMarkup,
			Remark:                remark,
		}
		if _, err := l.svcCtx.AccountPolicyModel.Insert(l.ctx, rec); err != nil {
			return nil, status.Errorf(codes.Internal, "insert account policy failed: %v", err)
		}
	} else {
		updated := *existing
		updated.SettleCycleType = norm.SettleCycleType
		updated.SettleDays = norm.SettleDays
		updated.SettleTime = norm.SettleTime
		updated.SettleTimezone = norm.SettleTimezone
		updated.RollingReserveEnabled = norm.RollingReserveEnabled
		updated.RollingReserveRate = norm.RollingReserveRate
		updated.RollingReserveDays = norm.RollingReserveDays
		updated.RollingReserveCap = norm.RollingReserveCap
		updated.FixedReserveTarget = norm.FixedReserveTarget
		updated.FixedReserveAutoFill = norm.FixedReserveAutoFill
		updated.AdvanceEnabled = norm.AdvanceEnabled
		updated.AdvanceLimit = norm.AdvanceLimit
		updated.AdvanceAutoRepay = norm.AdvanceAutoRepay
		updated.WarnBalance = norm.WarnBalance
		updated.WithdrawFeeType = norm.WithdrawFeeType
		updated.WithdrawFeeRate = norm.WithdrawFeeRate
		updated.WithdrawFeeFixed = norm.WithdrawFeeFixed
		updated.WithdrawFxMarkup = norm.WithdrawFxMarkup
		updated.Remark = remark
		if err := l.svcCtx.AccountPolicyModel.Update(l.ctx, &updated); err != nil {
			return nil, status.Errorf(codes.Internal, "update account policy failed: %v", err)
		}
		_ = l.svcCtx.AccountPolicyModel.EvictCache(l.ctx, &updated)
	}

	saved, err := l.svcCtx.AccountPolicyModel.FindOneByAccountId(l.ctx, acc.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload account policy failed: %v", err)
	}
	return &pb.UpsertAccountPolicyResp{Policy: toAccountPolicyInfo(saved)}, nil
}
