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

// ListCommissionPlansLogic 查询代理与介绍人定时返佣结算方案列表。
type ListCommissionPlansLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListCommissionPlansLogic 创建返佣结算方案查询处理器。
func NewListCommissionPlansLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCommissionPlansLogic {
	return &ListCommissionPlansLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListCommissionPlans 按受益人、计佣币种、结算周期与启停状态分页返回定时返佣结算方案。
func (l *ListCommissionPlansLogic) ListCommissionPlans(in *pb.ListCommissionPlansReq) (*pb.ListCommissionPlansResp, error) {
	cond := sq.And{}
	if in.BeneficiaryType > 0 {
		cond = append(cond, sq.Eq{"beneficiary_type": in.BeneficiaryType})
	}
	if in.BeneficiaryId > 0 {
		cond = append(cond, sq.Eq{"beneficiary_id": in.BeneficiaryId})
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		cond = append(cond, sq.Eq{"currency": ccy})
	}
	if in.SettleCycle > 0 {
		cond = append(cond, sq.Eq{"settle_cycle": in.SettleCycle})
	}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}

	cols := []string{
		"id", "plan_code", "beneficiary_type", "beneficiary_id", "currency",
		"settle_cycle", "settle_day", "settle_time", "settle_timezone",
		"holiday_defer", "grace_days", "min_payout_amount", "deduct_refund",
		"deduct_dispute", "payout_mode", "auto_approve", "payout_currency",
		"payout_target_info", "status", "remark", "updated_by", "created_at", "updated_at",
	}
	total, rows, err := queryPagedRows[*model.TLedgerCommissionPlan](
		l.ctx, l.svcCtx.DB, "t_ledger_commission_plan",
		cols, cond, "id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}

	items := make([]*pb.CommissionPlanInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, commissionPlanToPB(r))
	}
	return &pb.ListCommissionPlansResp{Total: total, Items: items}, nil
}
