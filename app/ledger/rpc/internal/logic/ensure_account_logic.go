package logic

import (
	"context"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// EnsureAccountLogic 负责按 (owner_type, owner_id, account_sub_type, currency) 幂等开户并返回最新六池余额。
type EnsureAccountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewEnsureAccountLogic 创建账户幂等开户处理器。
func NewEnsureAccountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *EnsureAccountLogic {
	return &EnsureAccountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// EnsureAccount 幂等确保目标主体币种资金账户存在（已存在则直接返回实时行）。
func (l *EnsureAccountLogic) EnsureAccount(in *pb.EnsureAccountReq) (*pb.EnsureAccountResp, error) {
	if in.OwnerType < int32(kernel.OwnerMerchant) || in.OwnerType > int32(kernel.OwnerReferrer) {
		return nil, status.Error(codes.InvalidArgument, "invalid owner_type: must be in [1, 4]")
	}
	if int64(in.OwnerType) != kernel.OwnerPlatform && in.OwnerId == 0 {
		return nil, status.Error(codes.InvalidArgument, "owner_id is required for non-platform owner")
	}
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if len(currency) < 2 || len(currency) > 16 {
		return nil, status.Error(codes.InvalidArgument, "currency must be 2-16 characters")
	}
	subType := strings.ToUpper(strings.TrimSpace(in.AccountSubType))
	if subType == "" {
		subType = kernel.SubTypeMain
	}
	if len(subType) > 32 {
		return nil, status.Error(codes.InvalidArgument, "account_sub_type exceeds 32 characters")
	}

	accNo := fmt.Sprintf("ACC%d_%d_%s_%s", in.OwnerType, in.OwnerId, subType, currency)
	if _, err := l.svcCtx.DB.ExecCtx(l.ctx,
		`INSERT IGNORE INTO t_account (account_no, owner_type, owner_id, account_sub_type, currency, status)
		 VALUES (?, ?, ?, ?, ?, 1)`,
		accNo, in.OwnerType, in.OwnerId, subType, currency,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "ensure account %s: %v", accNo, err)
	}

	const q = `SELECT id, account_no, owner_type, owner_id, account_sub_type, currency,
	                  available_balance, pending_balance, frozen_balance,
	                  rolling_reserve_balance, fixed_reserve_balance, advance_balance,
	                  status, version, created_at, updated_at
	             FROM t_account
	            WHERE owner_type = ? AND owner_id = ? AND account_sub_type = ? AND currency = ?`
	var row model.TAccount
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &row, q, in.OwnerType, in.OwnerId, subType, currency); err != nil {
		return nil, status.Errorf(codes.Internal, "reload ensured account %s: %v", accNo, err)
	}
	return &pb.EnsureAccountResp{Account: toAccountInfoFromModel(&row)}, nil
}
