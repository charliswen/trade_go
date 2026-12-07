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

// ListCommissionRulesLogic 查询代理与介绍人返佣费率规则列表。
type ListCommissionRulesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListCommissionRulesLogic 创建返佣费率规则查询处理器。
func NewListCommissionRulesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCommissionRulesLogic {
	return &ListCommissionRulesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListCommissionRules 按受益人、适用商户、业务类型、币种与状态分页返回按优先级排序的返佣规则。
func (l *ListCommissionRulesLogic) ListCommissionRules(in *pb.ListCommissionRulesReq) (*pb.ListCommissionRulesResp, error) {
	cond := sq.And{}
	if in.BeneficiaryType > 0 {
		cond = append(cond, sq.Eq{"beneficiary_type": in.BeneficiaryType})
	}
	if in.BeneficiaryId > 0 {
		cond = append(cond, sq.Eq{"beneficiary_id": in.BeneficiaryId})
	}
	if in.MerchantId > 0 {
		cond = append(cond, sq.Eq{"merchant_id": in.MerchantId})
	}
	if in.BizType > 0 {
		cond = append(cond, sq.Eq{"biz_type": in.BizType})
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		cond = append(cond, sq.Eq{"currency": ccy})
	}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}

	cols := []string{
		"id", "rule_code", "beneficiary_type", "beneficiary_id", "merchant_id",
		"biz_type", "method_code", "country_code", "currency", "calc_mode",
		"base_fee_rate", "base_fixed_fee", "comm_rate", "comm_fixed_amount",
		"min_comm_amount", "max_comm_amount", "priority", "effective_at", "expire_at",
		"status", "remark", "created_by", "updated_by", "created_at", "updated_at",
	}
	total, rows, err := queryPagedRows[*model.TLedgerCommissionRule](
		l.ctx, l.svcCtx.DB, "t_ledger_commission_rule",
		cols, cond, "priority ASC, id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}

	items := make([]*pb.CommissionRuleInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, commissionRuleToPB(r))
	}
	return &pb.ListCommissionRulesResp{Total: total, Items: items}, nil
}
