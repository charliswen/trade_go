package logic

import (
	"context"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/ledger/model"
	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

// ListAccountsLogic 处理多币种六池资金账户分页查询（直连 MySQL 保证余额展示实时准确）。
type ListAccountsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListAccountsLogic 创建资金账户分页查询处理器。
func NewListAccountsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListAccountsLogic {
	return &ListAccountsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListAccounts 支持按主体类型、主体 ID 和币种分页筛选资金账户。
func (l *ListAccountsLogic) ListAccounts(in *pb.ListAccountsReq) (*pb.ListAccountsResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

	cond := sq.And{}
	if in.OwnerType > 0 {
		cond = append(cond, sq.Eq{"owner_type": in.OwnerType})
	}
	if in.OwnerId > 0 {
		cond = append(cond, sq.Eq{"owner_id": in.OwnerId})
	}
	if cc := strings.ToUpper(strings.TrimSpace(in.Currency)); cc != "" {
		cond = append(cond, sq.Eq{"currency": cc})
	}

	countSQL, countArgs, err := dbx.Builder().Select("COUNT(*)").From("t_account").Where(cond).ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build account count sql failed: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count accounts failed: %v", err)
	}
	if total == 0 {
		return &pb.ListAccountsResp{Total: 0}, nil
	}

	listSQL, listArgs, err := dbx.Builder().
		Select("id", "account_no", "owner_type", "owner_id", "account_sub_type", "currency",
			"available_balance", "pending_balance", "frozen_balance",
			"rolling_reserve_balance", "fixed_reserve_balance", "advance_balance",
			"status", "version", "created_at", "updated_at").
		From("t_account").
		Where(cond).
		OrderBy("id DESC").
		Limit(size).
		Offset(offset).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build account list sql failed: %v", err)
	}
	var rows []*model.TAccount
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list accounts failed: %v", err)
	}

	items := make([]*pb.AccountInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, toAccountInfoFromModel(r))
	}
	return &pb.ListAccountsResp{Total: total, Items: items}, nil
}
