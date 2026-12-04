package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/governor"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/money"
)

// EstimateChannelCostLogic 负责基于热更新二级缓存中的通道成本规则，为交易终态入账或运营试算提供全 decimal 精准计费。
type EstimateChannelCostLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewEstimateChannelCostLogic 创建通道成本精确试算处理器。
func NewEstimateChannelCostLogic(ctx context.Context, svcCtx *svc.ServiceContext) *EstimateChannelCostLogic {
	return &EstimateChannelCostLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// EstimateChannelCost 匹配最优成本/返佣规则并计算最终费用（含阶梯、封底、封顶与 6 位小数精算）。
func (l *EstimateChannelCostLogic) EstimateChannelCost(in *pb.EstimateChannelCostReq) (*pb.EstimateChannelCostResp, error) {
	chCode := strings.TrimSpace(in.ChannelCode)
	if chCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code is required")
	}
	if in.BizType != 1 && in.BizType != 2 {
		return nil, status.Error(codes.InvalidArgument, "biz_type must be 1 (payin) or 2 (payout)")
	}
	amt, err := money.Parse(in.Amount)
	if err != nil || amt.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid amount %q", in.Amount)
	}
	dailyVol, err := parseOptionalDecimal(in.DailyVolume)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid daily_volume: %v", err)
	}
	monthVol, err := parseOptionalDecimal(in.MonthlyVolume)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid monthly_volume: %v", err)
	}

	at := time.Now().UTC()
	if s := strings.TrimSpace(in.AtTime); s != "" {
		parsed, pErr := time.Parse(time.RFC3339, s)
		if pErr != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid at_time %q: %v", s, pErr)
		}
		at = parsed.UTC()
	}

	rows, err := l.svcCtx.ConfigCache.GetCostRules(l.ctx, chCode, int64(in.BizType))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load channel cost rules failed: %v", err)
	}
	specs := convertCostRuleSpecs(rows)

	isComm := int64(in.IsCommercial)
	// proto3 默认 int32=0；若未显式区分卡片属性（card_scope=0 且 is_commercial=0），仍按传入值匹配
	res := governor.CalculateChannelCost(governor.CostCalcInput{
		ChannelCode:      chCode,
		ChannelAccountID: int64(in.ChannelAccountId),
		ChannelProductID: int64(in.ChannelProductId),
		BizType:          int64(in.BizType),
		FeeScene:         int64(in.FeeScene),
		CardScope:        int64(in.CardScope),
		IsCommercial:     isComm,
		Currency:         strings.ToUpper(strings.TrimSpace(in.Currency)),
		Amount:           amt,
		DailyVolume:      dailyVol,
		MonthlyVolume:    monthVol,
		At:               at,
	}, specs)

	if !res.Matched {
		return &pb.EstimateChannelCostResp{Matched: false}, nil
	}
	return &pb.EstimateChannelCostResp{
		Matched:     true,
		RuleId:      uint64(res.RuleID),
		RuleCode:    res.RuleCode,
		FeeScene:    int32(res.FeeScene),
		CalcMode:    int32(res.CalcMode),
		Rate:        res.Rate.String(),
		FixedFee:    res.FixedFee.String(),
		RawFee:      res.RawFee.String(),
		FeeAmount:   res.FeeAmount.String(),
		FeeCurrency: res.FeeCurrency,
		IsRebate:    res.IsRebate,
	}, nil
}
