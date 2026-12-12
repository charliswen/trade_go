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

// ListPayoutOrdersLogic 支持全量独立多维条件与服务端时间窗分页检索代付订单列表。
type ListPayoutOrdersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutOrdersLogic 创建代付订单分页查询处理器。
func NewListPayoutOrdersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutOrdersLogic {
	return &ListPayoutOrdersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// parsePayoutQueryTime 解析客户端传入的查询时间（兼容 RFC3339 / YYYY-MM-DD HH:MM:SS / YYYY-MM-DD）。
func parsePayoutQueryTime(raw string, endOfDay bool) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		if endOfDay {
			return t.UTC().Add(24*time.Hour - time.Second), true
		}
		return t.UTC(), true
	}
	return time.Time{}, false
}

// ListPayoutOrders 分页查询 t_payout_order（每个过滤维度独立生效，杜绝单输入框混查）。
func (l *ListPayoutOrdersLogic) ListPayoutOrders(in *pb.ListPayoutOrdersReq) (*pb.ListPayoutOrdersResp, error) {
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
		ph := make([]string, 0, len(in.Statuses))
		for _, st := range in.Statuses {
			if st > 0 {
				ph = append(ph, "?")
				args = append(args, st)
			}
		}
		if len(ph) > 0 {
			conds = append(conds, "`status` IN ("+strings.Join(ph, ",")+")")
		}
	} else if in.Status > 0 {
		conds = append(conds, "`status` = ?")
		args = append(args, in.Status)
	}
	if orderNo := strings.TrimSpace(in.OrderNo); orderNo != "" {
		conds = append(conds, "`order_no` = ?")
		args = append(args, orderNo)
	}
	if mo := strings.TrimSpace(in.MerchantOrderNo); mo != "" {
		conds = append(conds, "`merchant_order_no` = ?")
		args = append(args, mo)
	}
	if chOrderNo := strings.TrimSpace(in.ChannelOrderNo); chOrderNo != "" {
		conds = append(conds, "`channel_order_no` = ?")
		args = append(args, chOrderNo)
	}
	if batchNo := strings.TrimSpace(in.BatchNo); batchNo != "" {
		conds = append(conds, "`batch_no` = ?")
		args = append(args, batchNo)
	}
	if mc := strings.ToUpper(strings.TrimSpace(in.MethodCode)); mc != "" {
		conds = append(conds, "`method_code` = ?")
		args = append(args, mc)
	}
	if in.DeductMode > 0 {
		conds = append(conds, "`deduct_mode` = ?")
		args = append(args, in.DeductMode)
	}
	if in.HasNotifyStatus {
		conds = append(conds, "`notify_status` = ?")
		args = append(args, in.NotifyStatus)
	}
	if memberID := strings.TrimSpace(in.MemberId); memberID != "" {
		conds = append(conds, "`member_id` = ?")
		args = append(args, memberID)
	}
	if platformUserNo := strings.TrimSpace(in.PlatformUserNo); platformUserNo != "" {
		conds = append(conds, "`platform_user_no` = ?")
		args = append(args, platformUserNo)
	}
	if payeeName := strings.TrimSpace(in.PayeeName); payeeName != "" {
		conds = append(conds, "`payee_name` LIKE ?")
		args = append(args, "%"+payeeName+"%")
	}
	if payeeAcct := strings.TrimSpace(in.PayeeAccount); payeeAcct != "" {
		// 兼容明文账号哈希检索（PCI 卡出款零明文落库）与脱敏后四位/账号后缀检索
		acctHash := hashPayeeAccount(payeeAcct, looksLikeCardPAN(payeeAcct))
		conds = append(conds, "(`payee_account` = ? OR `payee_account_hash` = ? OR `payee_account` LIKE ?)")
		args = append(args, payeeAcct, acctHash, "%"+payeeAcct)
	}
	if st, ok := parsePayoutQueryTime(in.StartTime, false); ok {
		conds = append(conds, "`created_at` >= ?")
		args = append(args, st)
	}
	if et, ok := parsePayoutQueryTime(in.EndTime, true); ok {
		conds = append(conds, "`created_at` <= ?")
		args = append(args, et)
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_payout_order` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count payout orders: %v", err)
	}
	if total == 0 {
		return &pb.ListPayoutOrdersResp{Total: 0}, nil
	}

	cols := "`id`,`order_no`,`merchant_id`,`merchant_no`,`business_type`,`app_id`,`merchant_order_no`,`batch_no`,`channel_order_no`,`order_from`,`method_code`,`country_code`,`currency`,`deduct_mode`,`apply_amount`,`success_amount`,`failed_amount`,`refunded_amount`,`pending_refund_amount`,`merchant_fee`,`fee_rule_snapshot`,`actual_deduct_amount`,`payee_receive_amount`,`channel_cost_fee`,`agent_commission`,`channel_rebate`,`platform_profit`,`payee_type`,`bank_code`,`bank_name`,`bank_branch`,`swift_bic`,`routing_no`,`payee_account`,`payee_name`,`payee_phone`,`payee_email`,`cert_type`,`cert_no`,`province`,`city`,`is_unclaimed`,`draw_token`,`draw_url`,`claimed_at`,`channel_code`,`account_code`,`channel_product_id`,`freeze_no`,`ledger_journal_no`,`notify_url`,`client_ip`,`status`,`partial_refund_mode`,`partial_refund_status`,`notify_status`,`std_error_code`,`raw_error_code`,`fail_reason`,`receipt_file_key`,`extra_param`,`remark`,`completed_at`,`created_at`,`updated_at`"
	query := fmt.Sprintf("SELECT %s FROM `t_payout_order` %s ORDER BY `id` DESC LIMIT ? OFFSET ?", cols, where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)

	var rows []model.TPayoutOrder
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list payout orders: %v", err)
	}
	orderNos := make([]string, 0, len(rows))
	items := make([]*pb.PayoutOrderInfo, 0, len(rows))
	for i := range rows {
		orderNos = append(orderNos, rows[i].OrderNo)
		items = append(items, orderToPB(&rows[i]))
	}
	if l.svcCtx.OrderModel != nil && len(orderNos) > 0 {
		if idMap, mErr := l.svcCtx.OrderModel.FindUserIdentityMapByOrderNos(l.ctx, orderNos); mErr == nil {
			for _, it := range items {
				if pair, ok := idMap[it.OrderNo]; ok {
					it.MemberId = pair[0]
					it.PlatformUserNo = pair[1]
				}
			}
		}
	}
	return &pb.ListPayoutOrdersResp{Total: total, Items: items}, nil
}
