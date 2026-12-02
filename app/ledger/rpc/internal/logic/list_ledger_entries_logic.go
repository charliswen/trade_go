package logic

import (
	"context"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/ledger/model"
	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
)

// ListLedgerEntriesLogic 处理账务复式分录明细流水（t_ledger_entry）的分页筛选查询。
type ListLedgerEntriesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListLedgerEntriesLogic 创建分录明细查询处理器。
func NewListLedgerEntriesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListLedgerEntriesLogic {
	return &ListLedgerEntriesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListLedgerEntries 支持按账户、主体、币种、业务事件类型与业务单号倒序分页检索复式分录。
func (l *ListLedgerEntriesLogic) ListLedgerEntries(in *pb.ListLedgerEntriesReq) (*pb.ListLedgerEntriesResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

	cond := sq.And{}
	if in.AccountId > 0 {
		cond = append(cond, sq.Eq{"account_id": in.AccountId})
	}
	if in.OwnerType > 0 {
		cond = append(cond, sq.Eq{"owner_type": in.OwnerType})
	}
	if in.OwnerId > 0 {
		cond = append(cond, sq.Eq{"owner_id": in.OwnerId})
	}
	if cc := strings.ToUpper(strings.TrimSpace(in.Currency)); cc != "" {
		cond = append(cond, sq.Eq{"currency": cc})
	}
	if bt := strings.TrimSpace(in.BizType); bt != "" {
		cond = append(cond, sq.Eq{"biz_type": bt})
	}
	if bn := strings.TrimSpace(in.BizNo); bn != "" {
		cond = append(cond, sq.Eq{"biz_no": bn})
	}

	countSQL, countArgs, err := dbx.Builder().Select("COUNT(*)").From("t_ledger_entry").Where(cond).ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build ledger entry count sql failed: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count ledger entries failed: %v", err)
	}
	if total == 0 {
		return &pb.ListLedgerEntriesResp{Total: 0}, nil
	}

	listSQL, listArgs, err := dbx.Builder().
		Select("id", "entry_no", "journal_no", "account_id", "owner_type", "owner_id",
			"currency", "pool_type", "direction", "biz_type", "biz_no",
			"amount", "balance_before", "balance_after", "remark", "created_at").
		From("t_ledger_entry").
		Where(cond).
		OrderBy("id DESC").
		Limit(size).
		Offset(offset).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build ledger entry list sql failed: %v", err)
	}
	var rows []*model.TLedgerEntry
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list ledger entries failed: %v", err)
	}

	items := make([]*pb.LedgerEntryInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.LedgerEntryInfo{
			Id:            uint64(r.Id),
			EntryNo:       r.EntryNo,
			JournalNo:     r.JournalNo,
			AccountId:     uint64(r.AccountId),
			OwnerType:     int32(r.OwnerType),
			OwnerId:       uint64(r.OwnerId),
			Currency:      r.Currency,
			PoolType:      int32(r.PoolType),
			Direction:     int32(r.Direction),
			BizType:       r.BizType,
			BizNo:         r.BizNo,
			Amount:        r.Amount.StringFixed(6),
			BalanceBefore: r.BalanceBefore.StringFixed(6),
			BalanceAfter:  r.BalanceAfter.StringFixed(6),
			Remark:        r.Remark,
			CreatedAt:     r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListLedgerEntriesResp{Total: total, Items: items}, nil
}
