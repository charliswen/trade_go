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

// ListPayinOrdersLogic 支持按独立单号、商户、渠道、产品、状态、回调、交易模式、消费者与时间区间分页检索代收订单。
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

// ListPayinOrders 多维独立条件分页查询 t_payin_order（严禁将多单号混用在同一参数内）。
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
	if acc := strings.TrimSpace(in.AccountCode); acc != "" {
		conds = append(conds, "`account_code` = ?")
		args = append(args, acc)
	}
	if cur := strings.ToUpper(strings.TrimSpace(in.Currency)); cur != "" {
		conds = append(conds, "`currency` = ?")
		args = append(args, cur)
	}
	if len(in.Statuses) > 0 {
		placeholders := make([]string, 0, len(in.Statuses))
		for _, st := range in.Statuses {
			if st > 0 {
				placeholders = append(placeholders, "?")
				args = append(args, st)
			}
		}
		if len(placeholders) > 0 {
			conds = append(conds, "`status` IN ("+strings.Join(placeholders, ",")+")")
		}
	} else if in.Status > 0 {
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
	if chOrderNo := strings.TrimSpace(in.ChannelOrderNo); chOrderNo != "" {
		conds = append(conds, "`channel_order_no` = ?")
		args = append(args, chOrderNo)
	}
	if mc := strings.ToUpper(strings.TrimSpace(in.MethodCode)); mc != "" {
		conds = append(conds, "`method_code` = ?")
		args = append(args, mc)
	}
	if in.HasNotifyStatus {
		conds = append(conds, "`notify_status` = ?")
		args = append(args, in.NotifyStatus)
	}
	if in.HasLedgerStatus {
		conds = append(conds, "`ledger_status` = ?")
		args = append(args, in.LedgerStatus)
	}
	if in.TradeMode > 0 {
		conds = append(conds, "`trade_mode` = ?")
		args = append(args, in.TradeMode)
	}
	if cc := strings.ToUpper(strings.TrimSpace(in.CountryCode)); cc != "" {
		conds = append(conds, "`country_code` = ?")
		args = append(args, cc)
	}
	if memberID := strings.TrimSpace(in.MemberId); memberID != "" {
		conds = append(conds, "`member_id` = ?")
		args = append(args, memberID)
	}
	if platformUserNo := strings.TrimSpace(in.PlatformUserNo); platformUserNo != "" {
		conds = append(conds, "`platform_user_no` = ?")
		args = append(args, platformUserNo)
	}
	if clientIP := strings.TrimSpace(in.ClientIp); clientIP != "" {
		conds = append(conds, "`client_ip` = ?")
		args = append(args, clientIP)
	}
	if payerName := strings.TrimSpace(in.PayerName); payerName != "" {
		conds = append(conds, "`payer_name` = ?")
		args = append(args, payerName)
	}
	if payerEmail := strings.TrimSpace(in.PayerEmail); payerEmail != "" {
		conds = append(conds, "`payer_email` = ?")
		args = append(args, payerEmail)
	}
	if st, ok := parseQueryTime(in.StartTime); ok {
		conds = append(conds, "`created_at` >= ?")
		args = append(args, st)
	}
	if et, ok := parseQueryTime(in.EndTime); ok {
		conds = append(conds, "`created_at` <= ?")
		args = append(args, et)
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

	orderNos := make([]string, 0, len(rows))
	items := make([]*pb.PayinOrderInfo, 0, len(rows))
	for i := range rows {
		orderNos = append(orderNos, rows[i].OrderNo)
		items = append(items, orderToPB(&rows[i]))
	}
	if l.svcCtx.OrderModel != nil && len(orderNos) > 0 {
		if userMap, mErr := l.svcCtx.OrderModel.FindPlatformUserNoMapByOrderNos(l.ctx, orderNos); mErr == nil {
			for _, it := range items {
				it.PlatformUserNo = userMap[it.OrderNo]
			}
		}
	}
	return &pb.ListPayinOrdersResp{Total: total, Items: items}, nil
}
