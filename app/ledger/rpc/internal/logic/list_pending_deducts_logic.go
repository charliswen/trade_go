package logic

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// ListPendingDeductsLogic 负责分页查询余额不足待补扣队列（t_ledger_pending_deduct）。
type ListPendingDeductsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPendingDeductsLogic 创建待补扣队列查询处理器。
func NewListPendingDeductsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPendingDeductsLogic {
	return &ListPendingDeductsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPendingDeducts 支持按账户、商户、币种、来源类型、扣款状态与业务单号分页检索待补扣欠款记录。
func (l *ListPendingDeductsLogic) ListPendingDeducts(in *pb.ListPendingDeductsReq) (*pb.ListPendingDeductsResp, error) {
	cond := sq.And{}
	if in.AccountId > 0 {
		cond = append(cond, sq.Eq{"account_id": in.AccountId})
	}
	if in.MerchantId > 0 {
		cond = append(cond, sq.Eq{"merchant_id": in.MerchantId})
	}
	cond = appendTrimmedUpperFilter(cond, "currency", in.Currency)
	if in.SourceType > 0 {
		cond = append(cond, sq.Eq{"source_type": in.SourceType})
	}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	cond = appendTrimmedFilter(cond, "biz_no", in.BizNo)

	cols := []string{
		"id", "deduct_no", "account_id", "merchant_id", "currency", "source_type",
		"biz_no", "total_amount", "deducted_amount", "remain_amount", "status",
		"last_journal_no", "last_fail_reason", "deducted_at", "created_at", "updated_at",
	}
	total, rows, err := queryPagedRows[model.TLedgerPendingDeduct](
		l.ctx, l.svcCtx.DB, "t_ledger_pending_deduct", cols, cond, "id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}
	items := make([]*pb.PendingDeductInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toPendingDeductInfo(&rows[i]))
	}
	return &pb.ListPendingDeductsResp{Total: total, Items: items}, nil
}
