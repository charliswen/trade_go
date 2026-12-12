package logic

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// ListPayoutPartialRefundsLogic 分页查询代付部分成功退回工单列表。
type ListPayoutPartialRefundsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutPartialRefundsLogic 创建代付部分退回查询处理器。
func NewListPayoutPartialRefundsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutPartialRefundsLogic {
	return &ListPayoutPartialRefundsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutPartialRefunds 分页查询 t_payout_partial_refund。
func (l *ListPayoutPartialRefundsLogic) ListPayoutPartialRefunds(in *pb.ListPayoutPartialRefundsReq) (*pb.ListPayoutPartialRefundsResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	var conds []string
	var args []any
	if in.MerchantId > 0 {
		conds = append(conds, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	if orderNo := strings.TrimSpace(in.OrderNo); orderNo != "" {
		conds = append(conds, "`order_no` = ?")
		args = append(args, orderNo)
	}
	if in.Status > 0 {
		conds = append(conds, "`status` = ?")
		args = append(args, in.Status)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_payout_partial_refund` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count payout partial refunds: %v", err)
	}
	if total == 0 {
		return &pb.ListPayoutPartialRefundsResp{Total: 0}, nil
	}
	query := fmt.Sprintf("SELECT `id`,`refund_no`,`idempotent_key`,`order_no`,`merchant_id`,`merchant_no`,`merchant_order_no`,`channel_code`,`currency`,`apply_amount`,`success_amount`,`failed_amount`,`refund_amount`,`handle_mode`,`channel_auto_refund_supported`,`upstream_refund_status`,`upstream_verify_note`,`status`,`ledger_journal_no`,`fail_reason`,`operator_type`,`operator_id`,`reviewer_id`,`reviewed_at`,`completed_at`,`remark`,`created_at`,`updated_at` FROM `t_payout_partial_refund` %s ORDER BY `id` DESC LIMIT ? OFFSET ?", where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	var rows []model.TPayoutPartialRefund
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list payout partial refunds: %v", err)
	}
	items := make([]*pb.PayoutPartialRefundInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.PayoutPartialRefundInfo{
			Id:                 uint64(r.Id),
			RefundNo:           r.RefundNo,
			OrderNo:            r.OrderNo,
			MerchantId:         uint64(r.MerchantId),
			ChannelCode:        r.ChannelCode,
			Currency:           r.Currency,
			ApplyAmount:        r.ApplyAmount.String(),
			SuccessAmount:      r.SuccessAmount.String(),
			FailedAmount:       r.FailedAmount.String(),
			RefundAmount:       r.RefundAmount.String(),
			HandleMode:         int32(r.HandleMode),
			Status:             int32(r.Status),
			LedgerJournalNo:    r.LedgerJournalNo,
			UpstreamVerifyNote: r.UpstreamVerifyNote,
			CreatedAt:          r.CreatedAt.UTC().Format(time.RFC3339),
			OperatorId:         uint64(r.OperatorId),
			ReviewerId:         uint64(r.ReviewerId),
		})
	}
	return &pb.ListPayoutPartialRefundsResp{Total: total, Items: items}, nil
}
