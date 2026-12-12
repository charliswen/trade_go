package logic

import (
	"context"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// ListPayoutBatchesLogic 按商户、批次号、币种、状态与时间范围分页查询批量代付批次。
type ListPayoutBatchesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutBatchesLogic 创建批量代付批次列表查询处理器。
func NewListPayoutBatchesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutBatchesLogic {
	return &ListPayoutBatchesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutBatches 分页检索 t_payout_batch。
func (l *ListPayoutBatchesLogic) ListPayoutBatches(in *pb.ListPayoutBatchesReq) (*pb.ListPayoutBatchesResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	var conds []string
	var args []any
	if in.MerchantId > 0 {
		conds = append(conds, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	if batchNo := strings.TrimSpace(in.BatchNo); batchNo != "" {
		conds = append(conds, "`batch_no` = ?")
		args = append(args, batchNo)
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		conds = append(conds, "`currency` = ?")
		args = append(args, ccy)
	}
	if in.Status > 0 {
		conds = append(conds, "`status` = ?")
		args = append(args, in.Status)
	}
	if t, ok := parsePayoutQueryTime(in.StartTime, false); ok {
		conds = append(conds, "`created_at` >= ?")
		args = append(args, t)
	}
	if t, ok := parsePayoutQueryTime(in.EndTime, true); ok {
		conds = append(conds, "`created_at` <= ?")
		args = append(args, t)
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_payout_batch` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count payout batches: %v", err)
	}
	if total == 0 {
		return &pb.ListPayoutBatchesResp{Total: 0}, nil
	}

	cols := "`id`,`batch_no`,`merchant_id`,`merchant_no`,`currency`,`total_count`,`total_amount`,`success_count`,`success_amount`,`failed_count`,`status`,`file_key`,`operator_id`,`remark`,`created_at`,`updated_at`"
	query := fmt.Sprintf("SELECT %s FROM `t_payout_batch` %s ORDER BY `id` DESC LIMIT ? OFFSET ?", cols, where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)

	var rows []model.TPayoutBatch
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list payout batches: %v", err)
	}

	items := make([]*pb.PayoutBatchInfo, 0, len(rows))
	for i := range rows {
		items = append(items, batchToPB(&rows[i]))
	}
	return &pb.ListPayoutBatchesResp{Total: total, Items: items}, nil
}
