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

// ListReconcileDiffsLogic 分页查询三方对账差错明细列表。
type ListReconcileDiffsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListReconcileDiffsLogic 创建对账差错明细查询处理器。
func NewListReconcileDiffsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListReconcileDiffsLogic {
	return &ListReconcileDiffsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListReconcileDiffs 支持按批次号、通道编码、账期、差异类型、处置状态与业务单号筛选差错明细。
func (l *ListReconcileDiffsLogic) ListReconcileDiffs(in *pb.ListReconcileDiffsReq) (*pb.ListReconcileDiffsResp, error) {
	cond := sq.And{}
	if bn := strings.TrimSpace(in.BatchNo); bn != "" {
		cond = append(cond, sq.Eq{"batch_no": bn})
	}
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
	if in.DiffType > 0 {
		cond = append(cond, sq.Eq{"diff_type": in.DiffType})
	}
	if in.HandleStatus > 0 {
		cond = append(cond, sq.Eq{"handle_status": in.HandleStatus})
	}
	if on := strings.TrimSpace(in.OrderNo); on != "" {
		cond = append(cond, sq.Eq{"order_no": on})
	}

	cols := []string{
		"id", "diff_no", "batch_no", "channel_code", "reconcile_date", "biz_type", "currency",
		"order_no", "channel_order_no", "diff_type", "local_amount", "channel_amount",
		"local_status", "channel_status", "handle_status", "adjust_no", "handler_id",
		"handled_at", "remark", "created_at", "updated_at",
	}
	total, rows, err := queryPagedRows[*model.TLedgerReconcileDiff](
		l.ctx, l.svcCtx.DB, "t_ledger_reconcile_diff",
		cols, cond, "id DESC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}

	items := make([]*pb.ReconcileDiffInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, reconcileDiffToPB(r))
	}
	return &pb.ListReconcileDiffsResp{Total: total, Items: items}, nil
}
