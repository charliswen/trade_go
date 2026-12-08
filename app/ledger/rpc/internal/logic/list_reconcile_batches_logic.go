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

// ListReconcileBatchesLogic 查询日终三方对账批次列表。
type ListReconcileBatchesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListReconcileBatchesLogic 创建三方对账批次查询处理器。
func NewListReconcileBatchesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListReconcileBatchesLogic {
	return &ListReconcileBatchesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListReconcileBatches 支持按通道编码、账期、业务类型、币种、状态与批次号分页查询对账批次。
func (l *ListReconcileBatchesLogic) ListReconcileBatches(in *pb.ListReconcileBatchesReq) (*pb.ListReconcileBatchesResp, error) {
	cond := sq.And{}
	if cc := strings.TrimSpace(in.ChannelCode); cc != "" {
		cond = append(cond, sq.Eq{"channel_code": cc})
	}
	if rd := strings.TrimSpace(in.ReconcileDate); rd != "" {
		dt, err := parseRequiredDate(rd, "reconcile_date")
		if err != nil {
			return nil, err
		}
		cond = append(cond, sq.Eq{"reconcile_date": dt.Format("2006-01-02")})
	}
	if bt := strings.ToUpper(strings.TrimSpace(in.BizType)); bt != "" {
		cond = append(cond, sq.Eq{"biz_type": bt})
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		cond = append(cond, sq.Eq{"currency": ccy})
	}
	if in.Status > 0 {
		cond = append(cond, sq.Eq{"status": in.Status})
	}
	if bn := strings.TrimSpace(in.BatchNo); bn != "" {
		cond = append(cond, sq.Eq{"batch_no": bn})
	}

	cols := []string{
		"id", "batch_no", "channel_code", "reconcile_date", "biz_type", "currency",
		"local_count", "local_amount", "channel_count", "channel_amount",
		"channel_fee_amount", "diff_count", "status", "bill_file_key", "error_msg",
		"created_at", "updated_at",
	}
	total, rows, err := queryPagedRows[*model.TLedgerReconcileBatch](
		l.ctx, l.svcCtx.DB, "t_ledger_reconcile_batch",
		cols, cond, "reconcile_date DESC, id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}

	items := make([]*pb.ReconcileBatchInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, reconcileBatchToPB(r))
	}
	return &pb.ListReconcileBatchesResp{Total: total, Items: items}, nil
}
