package logic

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// ListReserveRecordsLogic 负责分页查询滚动保证金与人工定额保证金台账（t_ledger_reserve_record）。
type ListReserveRecordsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListReserveRecordsLogic 创建保证金台账查询处理器。
func NewListReserveRecordsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListReserveRecordsLogic {
	return &ListReserveRecordsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListReserveRecords 支持按账户、商户、币种、保证金类型、状态与关联单号分页检索保证金记录。
func (l *ListReserveRecordsLogic) ListReserveRecords(in *pb.ListReserveRecordsReq) (*pb.ListReserveRecordsResp, error) {
	cond := sq.And{}
	if in.AccountId > 0 {
		cond = append(cond, sq.Eq{"account_id": in.AccountId})
	}
	if in.MerchantId > 0 {
		cond = append(cond, sq.Eq{"merchant_id": in.MerchantId})
	}
	cond = appendTrimmedUpperFilter(cond, "currency", in.Currency)
	if in.ReserveType > 0 {
		cond = append(cond, sq.Eq{"reserve_type": in.ReserveType})
	}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	cond = appendTrimmedFilter(cond, "biz_no", in.BizNo)

	cols := []string{
		"id", "reserve_no", "account_id", "merchant_id", "currency", "reserve_type",
		"source_type", "biz_no", "amount", "released_amount", "deducted_amount",
		"remain_amount", "release_at", "released_at", "status", "hold_journal_no",
		"release_journal_no", "operator_id", "remark", "created_at", "updated_at",
	}
	total, rows, err := queryPagedRows[model.TLedgerReserveRecord](
		l.ctx, l.svcCtx.DB, "t_ledger_reserve_record", cols, cond, "id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}
	items := make([]*pb.ReserveRecordInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toReserveRecordInfo(&rows[i]))
	}
	return &pb.ListReserveRecordsResp{Total: total, Items: items}, nil
}
