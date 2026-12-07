package logic

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// ListDepositOrdersLogic 负责分页查询商户内充单列表（t_ledger_deposit_order）。
type ListDepositOrdersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListDepositOrdersLogic 创建商户内充单列表查询处理器。
func NewListDepositOrdersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListDepositOrdersLogic {
	return &ListDepositOrdersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListDepositOrders 支持按商户、目标入账币种、状态与内充单号倒序分页检索。
func (l *ListDepositOrdersLogic) ListDepositOrders(in *pb.ListDepositOrdersReq) (*pb.ListDepositOrdersResp, error) {
	cond := sq.And{}
	if in.MerchantId > 0 {
		cond = append(cond, sq.Eq{"merchant_id": in.MerchantId})
	}
	cond = appendTrimmedUpperFilter(cond, "target_currency", in.TargetCurrency)
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	cond = appendTrimmedFilter(cond, "deposit_no", in.DepositNo)

	cols := []string{
		"id", "deposit_no", "account_id", "merchant_id", "merchant_no",
		"origin_currency", "origin_amount", "target_currency", "fx_rate", "credit_amount",
		"merchant_voucher", "platform_voucher", "status", "source_channel", "ext_request_id",
		"journal_no", "reject_reason", "applicant_id", "reviewer_id",
		"reviewed_at", "completed_at", "remark", "created_at", "updated_at",
	}
	total, rows, err := queryPagedRows[model.TLedgerDepositOrder](
		l.ctx, l.svcCtx.DB, "t_ledger_deposit_order", cols, cond, "id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}
	items := make([]*pb.DepositOrderInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toDepositOrderInfo(&rows[i]))
	}
	return &pb.ListDepositOrdersResp{Total: total, Items: items}, nil
}
