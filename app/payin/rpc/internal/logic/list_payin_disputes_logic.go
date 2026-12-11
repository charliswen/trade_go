package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
)

// ListPayinDisputesLogic 分页查询正式拒付（Chargeback）案件列表，支持按退款转争议标记筛选。
type ListPayinDisputesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPayinDisputesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinDisputesLogic {
	return &ListPayinDisputesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListPayinDisputesLogic) ListPayinDisputes(in *pb.ListPayinDisputesReq) (*pb.ListPayinDisputesResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	where := []string{"1=1"}
	args := make([]any, 0, 10)
	if in.MerchantId > 0 {
		where = append(where, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	if s := strings.TrimSpace(in.OrderNo); s != "" {
		where = append(where, "`order_no` = ?")
		args = append(args, s)
	}
	if s := strings.TrimSpace(in.DisputeNo); s != "" {
		where = append(where, "`dispute_no` = ?")
		args = append(args, s)
	}
	if s := strings.TrimSpace(in.ChannelCode); s != "" {
		where = append(where, "`channel_code` = ?")
		args = append(args, s)
	}
	if in.Status > 0 {
		where = append(where, "`status` = ?")
		args = append(args, in.Status)
	}
	if in.DeductStatus > 0 {
		where = append(where, "`deduct_status` = ?")
		args = append(args, in.DeductStatus)
	}
	if in.IsAfterRefund == 0 || in.IsAfterRefund == 1 {
		where = append(where, "`is_after_refund` = ?")
		args = append(args, in.IsAfterRefund)
	}

	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(*) FROM `t_payin_dispute` WHERE "+whereSQL, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count disputes: %v", err)
	}
	if total == 0 {
		return &pb.ListPayinDisputesResp{}, nil
	}

	cols := "`id`,`dispute_no`,`channel_code`,`upstream_case_no`,`upstream_event_id`,`match_status`,`order_no`,`merchant_id`,`merchant_no`,`merchant_order_no`,`member_id`,`card_scheme`,`method_code`,`currency`,`order_amount`,`dispute_amount`,`reason_code`,`reason_desc`,`notified_at`,`source_pre_dispute_no`,`is_after_refund`,`related_refund_no`,`refunded_amount_snapshot`,`alert_sent`,`support_evidence`,`evidence_due_at`,`evidence_status`,`evidence_files`,`evidence_submitted_at`,`dispute_principal_deduct`,`dispute_fee`,`fee_rule_snapshot`,`channel_cost_fee`,`merchant_deduct_amount`,`deduct_status`,`ledger_journal_no`,`pending_deduct_no`,`reverse_journal_no`,`status`,`count_in_cb_rate`,`raw_payload`,`operator_id`,`closed_at`,`created_at`,`updated_at`"
	query := "SELECT " + cols + " FROM `t_payin_dispute` WHERE " + whereSQL + " ORDER BY `id` DESC LIMIT ? OFFSET ?"
	queryArgs := append(append([]any(nil), args...), pageSize, (page-1)*pageSize)

	var rows []model.TPayinDispute
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, queryArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list disputes: %v", err)
	}

	items := make([]*pb.PayinDisputeInfo, 0, len(rows))
	for i := range rows {
		items = append(items, disputeToPB(&rows[i]))
	}
	return &pb.ListPayinDisputesResp{
		Total: total,
		Items: items,
	}, nil
}
