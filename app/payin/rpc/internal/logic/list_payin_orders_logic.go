package logic

import (
	"context"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
)

// ListPayinOrdersLogic 支持按商户、通道、币种、支付方式、状态、平台单号及商户单号分页检索代收订单。
type ListPayinOrdersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayinOrdersLogic 创建代收订单分页查询处理器。
func NewListPayinOrdersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinOrdersLogic {
	return &ListPayinOrdersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayinOrders 多维筛选分页查询 t_payin_order。
func (l *ListPayinOrdersLogic) ListPayinOrders(in *pb.ListPayinOrdersReq) (*pb.ListPayinOrdersResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	var conds []string
	var args []any
	if in.MerchantId > 0 {
		conds = append(conds, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		conds = append(conds, "`channel_code` = ?")
		args = append(args, ch)
	}
	if cur := strings.ToUpper(strings.TrimSpace(in.Currency)); cur != "" {
		conds = append(conds, "`currency` = ?")
		args = append(args, cur)
	}
	if in.Status > 0 {
		conds = append(conds, "`status` = ?")
		args = append(args, in.Status)
	}
	if orderNo := strings.TrimSpace(in.OrderNo); orderNo != "" {
		conds = append(conds, "`order_no` = ?")
		args = append(args, orderNo)
	}
	if mOrderNo := strings.TrimSpace(in.MerchantOrderNo); mOrderNo != "" {
		conds = append(conds, "`merchant_order_no` = ?")
		args = append(args, mOrderNo)
	}
	if mc := strings.ToUpper(strings.TrimSpace(in.MethodCode)); mc != "" {
		conds = append(conds, "`method_code` = ?")
		args = append(args, mc)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_payin_order` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count payin orders: %v", err)
	}
	if total == 0 {
		return &pb.ListPayinOrdersResp{Total: 0}, nil
	}

	cols := "`id`,`order_no`,`merchant_id`,`merchant_no`,`business_type`,`app_id`,`merchant_order_no`,`channel_order_no`,`order_from`,`trade_mode`,`method_code`,`country_code`,`currency`,`amount`,`actual_paid_amount`,`merchant_fee`,`fee_rule_snapshot`,`channel_cost_fee`,`agent_commission`,`channel_rebate`,`platform_profit`,`settle_currency`,`settle_fx_rate`,`settle_amount`,`refunded_amount`,`disputed_amount`,`channel_code`,`account_code`,`channel_product_id`,`integration_mode`,`defer_pay`,`checkout_url`,`return_url`,`notify_url`,`member_id`,`payer_name`,`payer_email`,`payer_phone`,`client_ip`,`device_id`,`risk_score`,`risk_decision`,`status`,`ledger_status`,`notify_status`,`std_error_code`,`raw_error_code`,`fail_reason`,`receipt_file_key`,`subject`,`extra_param`,`expired_at`,`opened_at`,`paid_at`,`created_at`,`updated_at`"
	query := fmt.Sprintf("SELECT %s FROM `t_payin_order` %s ORDER BY `id` DESC LIMIT ? OFFSET ?", cols, where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)

	var rows []model.TPayinOrder
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list payin orders: %v", err)
	}

	items := make([]*pb.PayinOrderInfo, 0, len(rows))
	for i := range rows {
		items = append(items, orderToPB(&rows[i]))
	}
	return &pb.ListPayinOrdersResp{Total: total, Items: items}, nil
}
