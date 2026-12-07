package logic

import (
	"context"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/analytics/model"
	"trade_go/app/analytics/rpc/internal/svc"
	"trade_go/app/analytics/rpc/pb"
)

// ListDailyProfitLogic 分页查询日级多维交易与平台净毛利宽表（t_stats_trade_daily）。
type ListDailyProfitLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListDailyProfitLogic 创建日毛利分页查询处理器。
func NewListDailyProfitLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListDailyProfitLogic {
	return &ListDailyProfitLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListDailyProfit 支持按起止日期、业务类型、币种、商户分页查询 t_stats_trade_daily。
func (l *ListDailyProfitLogic) ListDailyProfit(in *pb.ListDailyProfitReq) (*pb.ListDailyProfitResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	var conds []string
	var args []any
	if sd := strings.TrimSpace(in.StartDate); sd != "" {
		conds = append(conds, "`stat_date` >= ?")
		args = append(args, sd)
	}
	if ed := strings.TrimSpace(in.EndDate); ed != "" {
		conds = append(conds, "`stat_date` <= ?")
		args = append(args, ed)
	}
	if in.BizType > 0 {
		conds = append(conds, "`biz_type` = ?")
		args = append(args, in.BizType)
	}
	if cur := strings.ToUpper(strings.TrimSpace(in.Currency)); cur != "" {
		conds = append(conds, "`currency` = ?")
		args = append(args, cur)
	}
	if in.MerchantId > 0 {
		conds = append(conds, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_stats_trade_daily` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count daily profit: %v", err)
	}
	if total == 0 {
		return &pb.ListDailyProfitResp{Total: 0}, nil
	}

	query := fmt.Sprintf("SELECT `id`,`stat_date`,`biz_type`,`merchant_id`,`agent_id`,`channel_code`,`channel_account_id`,`method_code`,`country_code`,`currency`,`total_count`,`success_count`,`partial_success_count`,`fail_count`,`create_fail_count`,`total_amount`,`success_amount`,`refund_count`,`refund_amount`,`pre_dispute_count`,`pre_dispute_amount`,`dispute_count`,`dispute_amount`,`merchant_income`,`channel_cost`,`agent_comm`,`channel_rebate`,`final_profit`,`usd_fx_rate`,`success_amount_usd`,`final_profit_usd`,`avg_latency_ms`,`p95_latency_ms`,`recalc_version`,`created_at`,`updated_at` FROM `t_stats_trade_daily` %s ORDER BY `stat_date` DESC, `id` DESC LIMIT ? OFFSET ?", where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)

	var rows []model.TStatsTradeDaily
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list daily profit: %v", err)
	}

	items := make([]*pb.DailyProfitItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.DailyProfitItem{
			StatDate:       r.StatDate.UTC().Format("2006-01-02"),
			BizType:        int32(r.BizType),
			Currency:       r.Currency,
			SuccessAmount:  r.SuccessAmount.String(),
			MerchantIncome: r.MerchantIncome.String(),
			ChannelCost:    r.ChannelCost.String(),
			AgentComm:      r.AgentComm.String(),
			ChannelRebate:  r.ChannelRebate.String(),
			FinalProfit:    r.FinalProfit.String(),
			FinalProfitUsd: r.FinalProfitUsd.String(),
			MerchantId:     uint64(r.MerchantId),
			ChannelCode:    r.ChannelCode,
			MethodCode:     r.MethodCode,
			TotalCount:     uint64(r.TotalCount),
			SuccessCount:   uint64(r.SuccessCount),
		})
	}
	return &pb.ListDailyProfitResp{Total: total, Items: items}, nil
}

func normalizePage(page, pageSize int64) (int64, int64) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}
