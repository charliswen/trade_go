package logic

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// ListAdjustOrdersLogic 负责分页查询人工调账与 Maker-Checker 审批单（t_ledger_adjust_order）。
type ListAdjustOrdersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListAdjustOrdersLogic 创建人工调账单查询处理器。
func NewListAdjustOrdersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListAdjustOrdersLogic {
	return &ListAdjustOrdersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListAdjustOrders 支持按账户、主体、币种、审批状态与调账单号倒序分页检索。
func (l *ListAdjustOrdersLogic) ListAdjustOrders(in *pb.ListAdjustOrdersReq) (*pb.ListAdjustOrdersResp, error) {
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
	cond = appendTrimmedFilter(cond, "adjust_no", in.AdjustNo)

	cols := []string{
		"id", "adjust_no", "account_id", "owner_type", "owner_id", "currency",
		"pool_type", "direction", "adjust_type", "amount", "status", "source_channel",
		"ext_request_id", "journal_no", "reason", "attachments",
		"applicant_id", "reviewer_id", "reviewed_at", "reject_reason", "created_at", "updated_at",
	}
	total, rows, err := queryPagedRows[model.TLedgerAdjustOrder](
		l.ctx, l.svcCtx.DB, "t_ledger_adjust_order", cols, cond, "id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}
	items := make([]*pb.AdjustOrderInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toAdjustOrderInfo(&rows[i]))
	}
	return &pb.ListAdjustOrdersResp{Total: total, Items: items}, nil
}
