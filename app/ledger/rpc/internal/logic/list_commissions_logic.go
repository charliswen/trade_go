package logic

import (
	"context"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// ListCommissionsLogic 查询代理与介绍人分润台账明细列表。
type ListCommissionsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListCommissionsLogic 创建分润明细台账查询处理器。
func NewListCommissionsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCommissionsLogic {
	return &ListCommissionsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListCommissions 支持按受益人、交易商户、币种、状态、结算单号及源业务单号分页查询分润记录。
func (l *ListCommissionsLogic) ListCommissions(in *pb.ListCommissionsReq) (*pb.ListCommissionsResp, error) {
	cond := sq.And{}
	if in.BeneficiaryType > 0 {
		cond = append(cond, sq.Eq{"beneficiary_type": in.BeneficiaryType})
	}
	if in.BeneficiaryId > 0 {
		cond = append(cond, sq.Eq{"agent_id": in.BeneficiaryId})
	}
	if in.MerchantId > 0 {
		cond = append(cond, sq.Eq{"merchant_id": in.MerchantId})
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		cond = append(cond, sq.Eq{"currency": ccy})
	}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	if sn := strings.TrimSpace(in.StatementNo); sn != "" {
		cond = append(cond, sq.Eq{"statement_no": sn})
	}
	if bn := strings.TrimSpace(in.BizNo); bn != "" {
		cond = append(cond, sq.Eq{"biz_no": bn})
	}

	cols := []string{
		"id", "commission_no", "beneficiary_type", "agent_id", "merchant_id",
		"biz_type", "biz_no", "entry_type", "method_code", "calc_mode", "rule_id",
		"currency", "order_amount", "merchant_fee", "base_fee_amount",
		"commission_rate", "comm_fixed_amount", "commission_amount",
		"status", "statement_no", "journal_no", "settled_at", "created_at",
	}
	total, rows, err := queryPagedRows[*model.TLedgerCommission](
		l.ctx, l.svcCtx.DB, "t_ledger_commission",
		cols, cond, "id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}

	items := make([]*pb.CommissionRecordInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, commissionToPB(r))
	}
	return &pb.ListCommissionsResp{Total: total, Items: items}, nil
}
