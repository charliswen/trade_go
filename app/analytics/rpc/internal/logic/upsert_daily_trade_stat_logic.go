package logic

import (
	"context"
	"errors"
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

// UpsertDailyTradeStatLogic 幂等写入或重算日级交易与毛利宽表（自动按 income - cost - comm + rebate 计算净毛利）。
type UpsertDailyTradeStatLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertDailyTradeStatLogic 创建日统计写入处理器。
func NewUpsertDailyTradeStatLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertDailyTradeStatLogic {
	return &UpsertDailyTradeStatLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertDailyTradeStat 按唯一维度键更新或插入 t_stats_trade_daily。
func (l *UpsertDailyTradeStatLogic) UpsertDailyTradeStat(in *pb.UpsertDailyTradeStatReq) (*pb.UpsertDailyTradeStatResp, error) {
	statDate, err := time.Parse("2006-01-02", strings.TrimSpace(in.StatDate))
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid stat_date (expect YYYY-MM-DD): %v", err)
	}
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if in.BizType != 1 && in.BizType != 2 || currency == "" {
		return nil, status.Error(codes.InvalidArgument, "valid biz_type (1/2) and currency are required")
	}

	parseDec := func(s string) decimal.Decimal {
		if strings.TrimSpace(s) == "" {
			return decimal.Zero
		}
		d, err := money.Parse(s)
		if err != nil {
			return decimal.Zero
		}
		return money.RoundAmount(d)
	}
	totalAmt := parseDec(in.TotalAmount)
	succAmt := parseDec(in.SuccessAmount)
	refAmt := parseDec(in.RefundAmount)
	income := parseDec(in.MerchantIncome)
	cost := parseDec(in.ChannelCost)
	comm := parseDec(in.AgentComm)
	rebate := parseDec(in.ChannelRebate)
	fxRate := decimal.NewFromInt(1)
	if strings.TrimSpace(in.UsdFxRate) != "" {
		if r, rErr := money.Parse(in.UsdFxRate); rErr == nil && r.IsPositive() {
			fxRate = r
		}
	}

	finalProfit := money.RoundAmount(income.Sub(cost).Sub(comm).Add(rebate))
	succUSD := money.RoundAmount(succAmt.Mul(fxRate))
	profitUSD := money.RoundAmount(finalProfit.Mul(fxRate))

	chCode := strings.TrimSpace(in.ChannelCode)
	method := strings.ToUpper(strings.TrimSpace(in.MethodCode))
	country := strings.ToUpper(strings.TrimSpace(in.CountryCode))

	existing, err := l.svcCtx.TradeDailyModel.FindOneByStatDateBizTypeMerchantIdChannelCodeChannelAccountIdMethodCodeCountryCodeCurrency(
		l.ctx, statDate, int64(in.BizType), int64(in.MerchantId), chCode, int64(in.ChannelAccountId), method, country, currency,
	)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query daily trade stat: %v", err)
	}
	if existing != nil {
		existing.AgentId = int64(in.AgentId)
		existing.TotalCount = int64(in.TotalCount)
		existing.SuccessCount = int64(in.SuccessCount)
		existing.FailCount = int64(in.FailCount)
		existing.TotalAmount = totalAmt
		existing.SuccessAmount = succAmt
		existing.RefundAmount = refAmt
		existing.MerchantIncome = income
		existing.ChannelCost = cost
		existing.AgentComm = comm
		existing.ChannelRebate = rebate
		existing.FinalProfit = finalProfit
		existing.UsdFxRate = fxRate
		existing.SuccessAmountUsd = succUSD
		existing.FinalProfitUsd = profitUSD
		existing.RecalcVersion++
		if err := l.svcCtx.TradeDailyModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update daily trade stat: %v", err)
		}
		return &pb.UpsertDailyTradeStatResp{Id: uint64(existing.Id), FinalProfit: finalProfit.String()}, nil
	}

	row := &model.TStatsTradeDaily{
		StatDate:         statDate,
		BizType:          int64(in.BizType),
		MerchantId:       int64(in.MerchantId),
		AgentId:          int64(in.AgentId),
		ChannelCode:      chCode,
		ChannelAccountId: int64(in.ChannelAccountId),
		MethodCode:       method,
		CountryCode:      country,
		Currency:         currency,
		TotalCount:       int64(in.TotalCount),
		SuccessCount:     int64(in.SuccessCount),
		FailCount:        int64(in.FailCount),
		TotalAmount:      totalAmt,
		SuccessAmount:    succAmt,
		RefundAmount:     refAmt,
		MerchantIncome:   income,
		ChannelCost:      cost,
		AgentComm:        comm,
		ChannelRebate:    rebate,
		FinalProfit:      finalProfit,
		UsdFxRate:        fxRate,
		SuccessAmountUsd: succUSD,
		FinalProfitUsd:   profitUSD,
		RecalcVersion:    1,
	}
	res, err := l.svcCtx.TradeDailyModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert daily trade stat: %v", err)
	}
	id, _ := res.LastInsertId()
	return &pb.UpsertDailyTradeStatResp{Id: uint64(id), FinalProfit: finalProfit.String()}, nil
}
