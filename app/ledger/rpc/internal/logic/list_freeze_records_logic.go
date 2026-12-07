package logic

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// ListFreezeRecordsLogic 负责分页筛选业务与人工冻结台账（t_ledger_freeze_record）。
type ListFreezeRecordsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListFreezeRecordsLogic 创建冻结台账查询处理器。
func NewListFreezeRecordsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListFreezeRecordsLogic {
	return &ListFreezeRecordsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListFreezeRecords 支持按账户、主体、币种、冻结类型、状态与业务单号分页检索冻结记录。
func (l *ListFreezeRecordsLogic) ListFreezeRecords(in *pb.ListFreezeRecordsReq) (*pb.ListFreezeRecordsResp, error) {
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
	if in.FreezeType > 0 {
		cond = append(cond, sq.Eq{"freeze_type": in.FreezeType})
	}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	cond = appendTrimmedFilter(cond, "biz_no", in.BizNo)

	cols := []string{
		"id", "freeze_no", "account_id", "owner_type", "owner_id", "currency",
		"freeze_type", "biz_no", "freeze_amount", "unfrozen_amount", "deducted_amount",
		"remain_amount", "status", "freeze_journal_no", "reason", "operator_type",
		"operator_id", "created_at", "updated_at",
	}
	total, rows, err := queryPagedRows[model.TLedgerFreezeRecord](
		l.ctx, l.svcCtx.DB, "t_ledger_freeze_record", cols, cond, "id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}
	items := make([]*pb.FreezeRecordInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toFreezeRecordInfo(&rows[i]))
	}
	return &pb.ListFreezeRecordsResp{Total: total, Items: items}, nil
}
