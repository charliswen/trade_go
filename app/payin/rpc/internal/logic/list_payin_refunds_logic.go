package logic

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
)

// ListPayinRefundsLogic 分页查询代收退款记录列表。
type ListPayinRefundsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayinRefundsLogic 创建退款列表查询处理器。
func NewListPayinRefundsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinRefundsLogic {
	return &ListPayinRefundsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayinRefunds 按商户、原单号、退款单号与状态分页查询 t_payin_refund。
func (l *ListPayinRefundsLogic) ListPayinRefunds(in *pb.ListPayinRefundsReq) (*pb.ListPayinRefundsResp, error) {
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
	if refundNo := strings.TrimSpace(in.RefundNo); refundNo != "" {
		conds = append(conds, "`refund_no` = ?")
		args = append(args, refundNo)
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
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_payin_refund` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count payin refunds: %v", err)
	}
	if total == 0 {
		return &pb.ListPayinRefundsResp{Total: 0}, nil
	}

	cols := "`id`,`refund_no`,`idempotent_key`,`order_no`,`merchant_id`,`merchant_no`,`merchant_order_no`,`merchant_refund_no`,`channel_code`,`channel_refund_no`,`method_code`,`currency`,`order_amount`,`refund_amount`,`refund_fee`,`channel_refund_cost`,`merchant_deduct_amount`,`reason_code`,`reason_detail`,`source_pre_dispute_no`,`status`,`deduct_status`,`ledger_journal_no`,`pending_deduct_no`,`fail_reason`,`operator_type`,`operator_id`,`completed_at`,`created_at`,`updated_at`"
	query := fmt.Sprintf("SELECT %s FROM `t_payin_refund` %s ORDER BY `id` DESC LIMIT ? OFFSET ?", cols, where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)

	var rows []model.TPayinRefund
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list payin refunds: %v", err)
	}

	items := make([]*pb.PayinRefundInfo, 0, len(rows))
	for i := range rows {
		items = append(items, refundToPB(&rows[i]))
	}
	return &pb.ListPayinRefundsResp{Total: total, Items: items}, nil
}

// refundToPB 将代收退款模型转换为标准 Protobuf 视图（含来源预拒付单号与完成时间）。
func refundToPB(r *model.TPayinRefund) *pb.PayinRefundInfo {
	if r == nil {
		return nil
	}
	completedAt := ""
	if r.CompletedAt.Valid {
		completedAt = r.CompletedAt.Time.UTC().Format(time.RFC3339)
	}
	return &pb.PayinRefundInfo{
		Id:                   uint64(r.Id),
		RefundNo:             r.RefundNo,
		IdempotentKey:        r.IdempotentKey,
		OrderNo:              r.OrderNo,
		MerchantId:           uint64(r.MerchantId),
		MerchantOrderNo:      r.MerchantOrderNo,
		MerchantRefundNo:     r.MerchantRefundNo,
		ChannelCode:          r.ChannelCode,
		ChannelRefundNo:      r.ChannelRefundNo,
		Currency:             r.Currency,
		OrderAmount:          r.OrderAmount.String(),
		RefundAmount:         r.RefundAmount.String(),
		RefundFee:            r.RefundFee.String(),
		MerchantDeductAmount: r.MerchantDeductAmount.String(),
		ReasonCode:           int32(r.ReasonCode),
		ReasonDetail:         r.ReasonDetail,
		Status:               int32(r.Status),
		DeductStatus:         int32(r.DeductStatus),
		LedgerJournalNo:      r.LedgerJournalNo,
		PendingDeductNo:      r.PendingDeductNo,
		FailReason:           r.FailReason,
		CreatedAt:            r.CreatedAt.UTC().Format(time.RFC3339),
		SourcePreDisputeNo:   r.SourcePreDisputeNo,
		CompletedAt:          completedAt,
	}
}
