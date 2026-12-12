package logic

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// ListWithdrawOrdersLogic 负责分页查询商户提现审批单列表（t_ledger_withdraw_order）。
type ListWithdrawOrdersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListWithdrawOrdersLogic 创建商户提现单查询处理器。
func NewListWithdrawOrdersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListWithdrawOrdersLogic {
	return &ListWithdrawOrdersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListWithdrawOrders 支持按商户、扣款币种、状态与提现单号倒序分页检索。
func (l *ListWithdrawOrdersLogic) ListWithdrawOrders(in *pb.ListWithdrawOrdersReq) (*pb.ListWithdrawOrdersResp, error) {
	cond := sq.And{}
	if in.MerchantId > 0 {
		cond = append(cond, sq.Eq{"merchant_id": in.MerchantId})
	}
	cond = appendTrimmedUpperFilter(cond, "currency", in.Currency)
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	cond = appendTrimmedFilter(cond, "withdraw_no", in.WithdrawNo)

	cols := []string{
		"id", "withdraw_no", "account_id", "merchant_id", "merchant_no", "currency",
		"apply_amount", "fee_amount", "payout_currency", "base_fx_rate", "fx_markup_rate",
		"fx_rate", "payout_amount", "wallet_address", "wallet_network", "is_first_test",
		"source_channel", "ext_request_id", "status", "freeze_no", "journal_no", "transfer_voucher", "tx_hash",
		"reject_reason", "applicant_id", "reviewer_id", "reviewed_at", "payer_id",
		"completed_at", "remark", "created_at", "updated_at",
	}
	total, rows, err := queryPagedRows[model.TLedgerWithdrawOrder](
		l.ctx, l.svcCtx.DB, "t_ledger_withdraw_order", cols, cond, "id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}
	items := make([]*pb.WithdrawOrderInfo, 0, len(rows))
	for i := range rows {
		items = append(items, toWithdrawOrderInfo(&rows[i]))
	}
	return &pb.ListWithdrawOrdersResp{Total: total, Items: items}, nil
}
