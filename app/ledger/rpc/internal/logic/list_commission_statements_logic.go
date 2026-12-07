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

// ListCommissionStatementsLogic 处理代理与介绍人周期返佣结算单分页筛选查询。
type ListCommissionStatementsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListCommissionStatementsLogic 创建返佣结算单分页查询处理器。
func NewListCommissionStatementsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCommissionStatementsLogic {
	return &ListCommissionStatementsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListCommissionStatements 支持按受益人、状态、账期键、币种与结算单号分页返回完整周期返佣结算单。
func (l *ListCommissionStatementsLogic) ListCommissionStatements(in *pb.ListCommissionStatementsReq) (*pb.ListCommissionStatementsResp, error) {
	cond := sq.And{}
	if in.BeneficiaryType > 0 {
		cond = append(cond, sq.Eq{"beneficiary_type": in.BeneficiaryType})
	}
	if in.BeneficiaryId > 0 {
		cond = append(cond, sq.Eq{"beneficiary_id": in.BeneficiaryId})
	}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	if pk := strings.TrimSpace(in.PeriodKey); pk != "" {
		cond = append(cond, sq.Eq{"period_key": pk})
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		cond = append(cond, sq.Eq{"currency": ccy})
	}
	if sn := strings.TrimSpace(in.StatementNo); sn != "" {
		cond = append(cond, sq.Eq{"statement_no": sn})
	}

	total, rows, err := queryPagedRows[*model.TLedgerCommissionStatement](
		l.ctx, l.svcCtx.DB, "t_ledger_commission_statement",
		statementSelectCols, cond, "id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}

	items := make([]*pb.CommissionStatementInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, commissionStatementToPB(r))
	}
	return &pb.ListCommissionStatementsResp{Total: total, Items: items}, nil
}
