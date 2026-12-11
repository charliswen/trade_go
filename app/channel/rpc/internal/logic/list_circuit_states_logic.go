package logic

import (
	"context"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/governor"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// ListCircuitStatesLogic 将已配置产品归并为方向、MID、方式和币种的实时监控项。
type ListCircuitStatesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListCircuitStatesLogic 创建实时熔断监控查询处理器。
func NewListCircuitStatesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCircuitStatesLogic {
	return &ListCircuitStatesLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}

func normalizeCircuitFilter(v string) string {
	return strings.ToUpper(strings.TrimSpace(v))
}

func validCircuitState(state governor.CircuitState) bool {
	return state == governor.CircuitOpen || state == governor.CircuitHalfOpen || state == governor.CircuitClosed
}

// ListCircuitStates 返回符合筛选条件的实时状态、精确加权成功率及全局阈值。
func (l *ListCircuitStatesLogic) ListCircuitStates(in *pb.ListCircuitStatesReq) (*pb.ListCircuitStatesResp, error) {
	if in.BizType < 0 || in.BizType > 2 {
		return nil, status.Error(codes.InvalidArgument, "biz_type must be 0, 1 or 2")
	}
	state := governor.CircuitState(normalizeCircuitFilter(in.State))
	if state != "" && !validCircuitState(state) {
		return nil, status.Error(codes.InvalidArgument, "state must be CLOSED, HALF_OPEN or OPEN")
	}
	q := "SELECT p.id AS product_id, p.biz_type, p.method_code, p.currency, p.daily_limit AS product_limit, " +
		"a.id AS account_id, a.account_code, a.account_name, a.mid, a.status AS account_status, " +
		"a.daily_limit AS account_limit, a.limit_timezone, c.channel_code, c.channel_name, c.adapter_code " +
		"FROM t_channel_product p JOIN t_channel_account a ON a.id = p.channel_account_id " +
		"JOIN t_channel c ON c.id = p.channel_id AND c.id = a.channel_id WHERE p.status <> 3"
	args := make([]any, 0, 2)
	if in.BizType != 0 {
		q += " AND p.biz_type = ?"
		args = append(args, in.BizType)
	}
	if currency := normalizeCircuitFilter(in.Currency); currency != "" {
		q += " AND UPPER(TRIM(p.currency)) = ?"
		args = append(args, currency)
	}
	q += " ORDER BY p.biz_type, c.channel_code, a.id, p.method_code, p.currency, p.id"
	var rows []governor.CircuitMonitorProduct
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query circuit products: %v", err)
	}
	cfg, _, err := loadGlobalCircuitConfig(l.ctx, l.svcCtx.DB)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load global circuit config: %v", err)
	}
	resp := &pb.ListCircuitStatesResp{Items: make([]*pb.CircuitMonitorItem, 0), GlobalConfig: cfg, WeightedSuccessRate: "1"}
	keyword := in.Keyword
	rules := make(map[int32][]governor.CircuitRuleSpec, 2)
	var sampleCount, successCount int64
	for _, g := range governor.GroupCircuitProducts(rows) {
		if !g.Matches(keyword) {
			continue
		}
		snap := l.svcCtx.CircuitBreaker.Snapshot(int64(g.BizType), g.ChannelCode, g.AccountID, g.MethodCode, g.Currency)
		if state != "" && snap.State != state {
			continue
		}
		specs, loaded := rules[g.BizType]
		if !loaded {
			specs, err = loadCircuitSpecs(l.ctx, l.svcCtx.ConfigCache, int64(g.BizType))
			if err != nil {
				return nil, status.Errorf(codes.Internal, "load matched circuit rules: %v", err)
			}
			rules[g.BizType] = specs
		}
		pct, limited, err := g.DailyUsage(l.ctx, l.svcCtx.QuotaTracker)
		if err != nil {
			return nil, status.Errorf(codes.Unavailable, "load daily circuit quota usage: %v", err)
		}
		item := &pb.CircuitMonitorItem{
			BizType: g.BizType, ChannelCode: g.ChannelCode, ChannelName: g.ChannelName, AdapterCode: g.AdapterCode,
			ChannelAccountId: uint64(g.AccountID), AccountCode: g.AccountCode, AccountName: g.AccountName,
			Mid: g.Mid, AccountStatus: g.AccountStatus, MethodCode: g.MethodCode, Currency: g.Currency,
			ProductCount: g.ProductCount(), State: string(snap.State), SuccessRate: snap.SuccessRate.String(),
			SampleCount: snap.SampleCount, ConsecFails: snap.ConsecFails, AvgLatencyMs: snap.AvgLatencyMs,
			CooldownLeftSec: snap.CooldownLeftSec, HalfOpenDone: snap.HalfOpenDone, HalfOpenTotal: snap.HalfOpenTotal,
			LastEvent: snap.LastEvent, UpdatedAt: circuitTimestamp(snap.UpdatedAt), DailyUsedPct: pct, HasDailyLimit: limited,
		}
		if rule := governor.MatchCircuitRule(specs, int64(g.BizType), g.ChannelCode, g.AccountID); rule != nil {
			item.MatchedRuleCode, item.MatchedRuleName = rule.RuleCode, rule.RuleName
		}
		resp.Items = append(resp.Items, item)
		resp.TotalCount++
		switch snap.State {
		case governor.CircuitOpen:
			resp.OpenCount++
		case governor.CircuitHalfOpen:
			resp.HalfOpenCount++
		default:
			resp.ClosedCount++
		}
		sampleCount += snap.SampleCount
		successCount += snap.SuccessCount
	}
	if sampleCount > 0 {
		resp.WeightedSuccessRate = decimal.NewFromInt(successCount).DivRound(decimal.NewFromInt(sampleCount), 8).String()
	}
	return resp, nil
}
