package logic

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// ListAdvanceRecordsLogic 负责分页查询预支资金与待归还台账（t_ledger_advance_record）。
type ListAdvanceRecordsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListAdvanceRecordsLogic 创建预支台账查询处理器。
func NewListAdvanceRecordsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListAdvanceRecordsLogic {
	return &ListAdvanceRecordsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListAdvanceRecords 支持按账户、主体、币种、归还状态与关联单号分页检索预支记录。
func (l *ListAdvanceRecordsLogic) ListAdvanceRecords(in *pb.ListAdvanceRecordsReq) (*pb.ListAdvanceRecordsResp, error) {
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
	cond = appendTrimmedUpperFilter(cond, "currency", in.Currency)
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	cond = appendTrimmedFilter(cond, "biz_no", in.BizNo)

	cols := []string{
		"id", "advance_no", "account_id", "owner_type", "owner_id", "currency",
		"advance_type", "biz_no", "principal_amount", "fee_amount", "repaid_amount",
		"remain_amount", "due_at", "repaid_at", "status", "grant_journal_no",
		"operator_id", "remark", "created_at", "updated_at",
	}
	total, rows, err := queryPagedRows[model.TLedgerAdvanceRecord](
		l.ctx, l.svcCtx.DB, "t_ledger_advance_record", cols, cond, "id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}
	items := make([]*pb.AdvanceRecordInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toAdvanceRecordInfo(&rows[i]))
	}
	return &pb.ListAdvanceRecordsResp{Total: total, Items: items}, nil
}
