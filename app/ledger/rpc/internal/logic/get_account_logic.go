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

	"github.com/charliswen/trade_go/app/ledger/kernel"
	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"
)

// GetAccountLogic 负责直连 MySQL 查询指定主体、子账户类型与币种的实时六池余额（绕过行缓存杜绝脏读）。
type GetAccountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetAccountLogic 创建账户实时余额查询处理器。
func NewGetAccountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetAccountLogic {
	return &GetAccountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetAccount 按 (owner_type, owner_id, account_sub_type, currency) 精确返回六池余额快照。
func (l *GetAccountLogic) GetAccount(in *pb.GetAccountReq) (*pb.GetAccountResp, error) {
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if in.OwnerType < 1 || in.OwnerType > 4 || currency == "" {
		return nil, status.Error(codes.InvalidArgument, "valid owner_type and currency are required")
	}
	subType := strings.TrimSpace(in.AccountSubType)
	if subType == "" {
		subType = kernel.SubTypeMain
	}

	const q = `SELECT id, account_no, owner_type, owner_id, account_sub_type, currency,
	                  available_balance, pending_balance, frozen_balance,
	                  rolling_reserve_balance, fixed_reserve_balance, advance_balance, status
	             FROM t_account
	            WHERE owner_type = ? AND owner_id = ? AND account_sub_type = ? AND currency = ?`
	var row accountRow
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &row, q, in.OwnerType, in.OwnerId, subType, currency); err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "ledger account not found")
		}
		return nil, status.Errorf(codes.Internal, "query ledger account failed: %v", err)
	}
	return &pb.GetAccountResp{Account: row.toPB()}, nil
}
