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

// ListPayinPreDisputesLogic 分页查询预拒付案件列表（支持按商户、原单号、预拒付单号、渠道、案件状态与扣款状态筛选）。
type ListPayinPreDisputesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPayinPreDisputesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinPreDisputesLogic {
	return &ListPayinPreDisputesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListPayinPreDisputesLogic) ListPayinPreDisputes(in *pb.ListPayinPreDisputesReq) (*pb.ListPayinPreDisputesResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	where := []string{"1=1"}
	args := make([]any, 0, 8)
	if in.MerchantId > 0 {
		where = append(where, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	if s := strings.TrimSpace(in.OrderNo); s != "" {
		where = append(where, "`order_no` = ?")
		args = append(args, s)
	}
	if s := strings.TrimSpace(in.PreDisputeNo); s != "" {
		where = append(where, "`pre_dispute_no` = ?")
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

	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(*) FROM `t_payin_pre_dispute` WHERE "+whereSQL, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count pre-disputes: %v", err)
	}
	if total == 0 {
		return &pb.ListPayinPreDisputesResp{}, nil
	}

	cols := "`id`,`pre_dispute_no`,`channel_code`,`upstream_case_no`,`upstream_event_id`,`match_status`,`order_no`,`merchant_id`,`merchant_no`,`merchant_order_no`,`card_scheme`,`method_code`,`currency`,`order_amount`,`pre_dispute_amount`,`reason_code`,`reason_desc`,`notified_at`,`handle_mode`,`refund_no`,`refund_amount`,`refund_status`,`refund_fail_reason`,`pre_dispute_fee`,`fee_rule_snapshot`,`channel_cost_fee`,`merchant_deduct_amount`,`deduct_status`,`ledger_journal_no`,`pending_deduct_no`,`status`,`converted_dispute_no`,`raw_payload`,`operator_id`,`resolved_at`,`created_at`,`updated_at`"
	query := "SELECT " + cols + " FROM `t_payin_pre_dispute` WHERE " + whereSQL + " ORDER BY `id` DESC LIMIT ? OFFSET ?"
	queryArgs := append(append([]any(nil), args...), pageSize, (page-1)*pageSize)

	var rows []model.TPayinPreDispute
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, queryArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list pre-disputes: %v", err)
	}

	items := make([]*pb.PayinPreDisputeInfo, 0, len(rows))
	for i := range rows {
		items = append(items, preDisputeToPB(&rows[i]))
	}
	return &pb.ListPayinPreDisputesResp{
		Total: total,
		Items: items,
	}, nil
}
