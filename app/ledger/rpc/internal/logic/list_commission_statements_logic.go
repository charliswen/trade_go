package logic

import (
	"context"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/ledger/model"
	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"
	"github.com/charliswen/trade_go/pkg/dbx"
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

// ListCommissionStatements 支持按受益人类型、受益人 ID、审核状态与账期键分页返回周期返佣结算单。
func (l *ListCommissionStatementsLogic) ListCommissionStatements(in *pb.ListCommissionStatementsReq) (*pb.ListCommissionStatementsResp, error) {
	_, size, offset := (dbx.PageReq{Page: in.Page, PageSize: in.PageSize}).Normalize()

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

	countSQL, countArgs, err := dbx.Builder().Select("COUNT(*)").From("t_ledger_commission_statement").Where(cond).ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build commission statement count sql failed: %v", err)
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, countSQL, countArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "count commission statements failed: %v", err)
	}
	if total == 0 {
		return &pb.ListCommissionStatementsResp{Total: 0}, nil
	}

	listSQL, listArgs, err := dbx.Builder().
		Select("id", "statement_no", "beneficiary_type", "beneficiary_id", "settle_cycle",
			"period_key", "currency", "net_payable_amount", "payout_mode", "status", "created_at").
		From("t_ledger_commission_statement").
		Where(cond).
		OrderBy("id DESC").
		Limit(size).
		Offset(offset).
		ToSql()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "build commission statement list sql failed: %v", err)
	}
	var rows []*model.TLedgerCommissionStatement
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list commission statements failed: %v", err)
	}

	items := make([]*pb.CommissionStatementInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.CommissionStatementInfo{
			Id:               uint64(r.Id),
			StatementNo:      r.StatementNo,
			BeneficiaryType:  int32(r.BeneficiaryType),
			BeneficiaryId:    uint64(r.BeneficiaryId),
			SettleCycle:      int32(r.SettleCycle),
			PeriodKey:        r.PeriodKey,
			Currency:         r.Currency,
			NetPayableAmount: r.NetPayableAmount.StringFixed(6),
			PayoutMode:       int32(r.PayoutMode),
			Status:           int32(r.Status),
			CreatedAt:        r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListCommissionStatementsResp{Total: total, Items: items}, nil
}
