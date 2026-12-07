package logic

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// ListPendingItemsLogic 负责分页查询待结算/在途资金台账（t_ledger_pending_item）。
type ListPendingItemsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPendingItemsLogic 创建待结算台账查询处理器。
func NewListPendingItemsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPendingItemsLogic {
	return &ListPendingItemsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPendingItems 支持按账户、商户、币种、结算状态与业务单号分页检索在途结算明细。
func (l *ListPendingItemsLogic) ListPendingItems(in *pb.ListPendingItemsReq) (*pb.ListPendingItemsResp, error) {
	cond := sq.And{}
	if in.AccountId > 0 {
		cond = append(cond, sq.Eq{"account_id": in.AccountId})
	}
	if in.MerchantId > 0 {
		cond = append(cond, sq.Eq{"merchant_id": in.MerchantId})
	}
	cond = appendTrimmedUpperFilter(cond, "currency", in.Currency)
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	cond = appendTrimmedFilter(cond, "biz_no", in.BizNo)

	cols := []string{
		"id", "item_no", "account_id", "merchant_id", "currency", "biz_type", "biz_no",
		"amount", "settled_amount", "settle_at", "settled_at", "hold_journal_no",
		"settle_journal_no", "status", "remark", "created_at", "updated_at",
	}
	total, rows, err := queryPagedRows[model.TLedgerPendingItem](
		l.ctx, l.svcCtx.DB, "t_ledger_pending_item", cols, cond, "id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}
	items := make([]*pb.PendingItemInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toPendingItemInfo(&rows[i]))
	}
	return &pb.ListPendingItemsResp{Total: total, Items: items}, nil
}
