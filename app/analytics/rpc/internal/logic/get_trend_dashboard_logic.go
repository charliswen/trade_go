package logic

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/analytics/model"
	"trade_go/app/analytics/rpc/internal/svc"
	"trade_go/app/analytics/rpc/pb"
	"trade_go/pkg/money"
)

// GetTrendDashboardLogic 按 5 维（总盘/通道/方式/商户/商户+方式）及时间跨度聚合展示交易趋势与净毛利，
// 严格按原币种分组汇总（严禁跨币种直接相加），全链路使用 shopspring/decimal 零浮点误差。
type GetTrendDashboardLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetTrendDashboardLogic 创建趋势看板查询处理器。
func NewGetTrendDashboardLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetTrendDashboardLogic {
	return &GetTrendDashboardLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetTrendDashboard 根据 range_type 查询小时表或日表，并按 dimension + currency 聚合输出时序点。
func (l *GetTrendDashboardLogic) GetTrendDashboard(in *pb.GetTrendDashboardReq) (*pb.GetTrendDashboardResp, error) {
	dim := strings.ToLower(strings.TrimSpace(in.Dimension))
	if dim == "" {
		dim = "total"
	}
	rangeType := strings.ToLower(strings.TrimSpace(in.RangeType))
	if rangeType == "" {
		rangeType = "month"
	}

	now := time.Now().UTC()
	if rangeType == "yesterday" {
		return l.queryHourlyTrend(dim, now, in)
	}
	return l.queryDailyTrend(dim, rangeType, now, in)
}

func (l *GetTrendDashboardLogic) queryHourlyTrend(dim string, now time.Time, in *pb.GetTrendDashboardReq) (*pb.GetTrendDashboardResp, error) {
	startHour := now.Add(-48 * time.Hour).Truncate(time.Hour)
	conds := []string{"`stat_hour` >= ?"}
	args := []any{startHour}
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
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		conds = append(conds, "`channel_code` = ?")
		args = append(args, ch)
	}

	var rows []model.TStatsTradeHourly
	query := "SELECT `id`,`stat_hour`,`biz_type`,`merchant_id`,`channel_code`,`channel_account_id`,`method_code`,`country_code`,`currency`,`total_count`,`success_count`,`fail_count`,`create_fail_count`,`pending_count`,`total_amount`,`success_amount`,`refund_count`,`refund_amount`,`avg_latency_ms`,`p95_latency_ms`,`timeout_count`,`circuit_open_count`,`created_at`,`updated_at` FROM `t_stats_trade_hourly` WHERE " + strings.Join(conds, " AND ") + " ORDER BY `stat_hour` ASC LIMIT 5000"
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query hourly trend: %v", err)
	}

	type agg struct {
		bucket, dimKey, currency string
		totalCnt, succCnt        uint64
		succAmt, refAmt          decimal.Decimal
	}
	buckets := make(map[string]*agg)
	for _, r := range rows {
		bucket := r.StatHour.UTC().Format("2006-01-02 15:00")
		dimKey := resolveDimKey(dim, r.MerchantId, r.ChannelCode, r.MethodCode)
		key := bucket + "|" + dimKey + "|" + r.Currency
		a, ok := buckets[key]
		if !ok {
			a = &agg{bucket: bucket, dimKey: dimKey, currency: r.Currency}
			buckets[key] = a
		}
		a.totalCnt += uint64(r.TotalCount)
		a.succCnt += uint64(r.SuccessCount)
		a.succAmt = a.succAmt.Add(r.SuccessAmount)
		a.refAmt = a.refAmt.Add(r.RefundAmount)
	}

	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	points := make([]*pb.TrendPoint, 0, len(keys))
	for _, k := range keys {
		a := buckets[k]
		points = append(points, &pb.TrendPoint{
			Bucket:        a.bucket,
			DimensionKey:  a.dimKey,
			Currency:      a.currency,
			TotalCount:    a.totalCnt,
			SuccessCount:  a.succCnt,
			SuccessAmount: money.RoundAmount(a.succAmt).String(),
			RefundAmount:  money.RoundAmount(a.refAmt).String(),
			FinalProfit:   "0",
		})
	}
	return &pb.GetTrendDashboardResp{Points: points}, nil
}

func (l *GetTrendDashboardLogic) queryDailyTrend(dim, rangeType string, now time.Time, in *pb.GetTrendDashboardReq) (*pb.GetTrendDashboardResp, error) {
	days := 31
	switch rangeType {
	case "half_year":
		days = 183
	case "year":
		days = 366
	}
	startDate := now.AddDate(0, 0, -days).Format("2006-01-02")
	conds := []string{"`stat_date` >= ?"}
	args := []any{startDate}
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
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		conds = append(conds, "`channel_code` = ?")
		args = append(args, ch)
	}

	var rows []model.TStatsTradeDaily
	query := "SELECT `id`,`stat_date`,`biz_type`,`merchant_id`,`agent_id`,`channel_code`,`channel_account_id`,`method_code`,`country_code`,`currency`,`total_count`,`success_count`,`partial_success_count`,`fail_count`,`create_fail_count`,`total_amount`,`success_amount`,`refund_count`,`refund_amount`,`pre_dispute_count`,`pre_dispute_amount`,`dispute_count`,`dispute_amount`,`merchant_income`,`channel_cost`,`agent_comm`,`channel_rebate`,`final_profit`,`usd_fx_rate`,`success_amount_usd`,`final_profit_usd`,`avg_latency_ms`,`p95_latency_ms`,`recalc_version`,`created_at`,`updated_at` FROM `t_stats_trade_daily` WHERE " + strings.Join(conds, " AND ") + " ORDER BY `stat_date` ASC LIMIT 5000"
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query daily trend: %v", err)
	}

	type agg struct {
		bucket, dimKey, currency   string
		totalCnt, succCnt          uint64
		succAmt, refAmt, profitAmt decimal.Decimal
	}
	buckets := make(map[string]*agg)
	for _, r := range rows {
		bucket := r.StatDate.UTC().Format("2006-01-02")
		dimKey := resolveDimKey(dim, r.MerchantId, r.ChannelCode, r.MethodCode)
		key := bucket + "|" + dimKey + "|" + r.Currency
		a, ok := buckets[key]
		if !ok {
			a = &agg{bucket: bucket, dimKey: dimKey, currency: r.Currency}
			buckets[key] = a
		}
		a.totalCnt += uint64(r.TotalCount)
		a.succCnt += uint64(r.SuccessCount)
		a.succAmt = a.succAmt.Add(r.SuccessAmount)
		a.refAmt = a.refAmt.Add(r.RefundAmount)
		a.profitAmt = a.profitAmt.Add(r.FinalProfit)
	}

	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	points := make([]*pb.TrendPoint, 0, len(keys))
	for _, k := range keys {
		a := buckets[k]
		points = append(points, &pb.TrendPoint{
			Bucket:        a.bucket,
			DimensionKey:  a.dimKey,
			Currency:      a.currency,
			TotalCount:    a.totalCnt,
			SuccessCount:  a.succCnt,
			SuccessAmount: money.RoundAmount(a.succAmt).String(),
			RefundAmount:  money.RoundAmount(a.refAmt).String(),
			FinalProfit:   money.RoundAmount(a.profitAmt).String(),
		})
	}
	return &pb.GetTrendDashboardResp{Points: points}, nil
}

func resolveDimKey(dim string, merchantID int64, channelCode, methodCode string) string {
	switch dim {
	case "channel":
		return channelCode
	case "method":
		return methodCode
	case "merchant":
		return strconv.FormatInt(merchantID, 10)
	case "merchant_method":
		return fmt.Sprintf("%d:%s", merchantID, methodCode)
	default:
		return "TOTAL"
	}
}
