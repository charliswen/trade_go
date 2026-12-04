package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/router"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/payutil"
)

// SelectRouteLogic 实现代收/代付下单前的智能路由选路 RPC：
// 从二级热更新缓存加载多档位通道产品、多主体策略（商户 > 商户组 > 直属代理 > 上级代理链）与路由规则，
// 委托 app/channel/router 纯领域引擎输出有序的候选通道产品列表。
type SelectRouteLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSelectRouteLogic 创建智能路由选路处理器。
func NewSelectRouteLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SelectRouteLogic {
	return &SelectRouteLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SelectRoute 返回满足当前交易条件与分级继承策略的有序候选通道产品。
func (l *SelectRouteLogic) SelectRoute(in *pb.SelectRouteReq) (*pb.SelectRouteResp, error) {
	if in.BizType != 1 && in.BizType != 2 {
		return nil, status.Error(codes.InvalidArgument, "biz_type must be 1 (payin) or 2 (payout)")
	}
	currency := payutil.NormalizeCurrencyCode(in.Currency)
	if currency == "" {
		return nil, status.Errorf(codes.InvalidArgument, "valid ISO 4217 currency is required, got %q", in.Currency)
	}
	country := ""
	if strings.TrimSpace(in.CountryCode) != "" {
		country = payutil.NormalizeCountryCode(in.CountryCode)
		if country == "" {
			return nil, status.Errorf(codes.InvalidArgument, "invalid country_code %q", in.CountryCode)
		}
	}
	amount, err := parseOptionalDecimal(in.Amount)
	if err != nil || amount.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid amount %q", in.Amount)
	}

	// 1. 解析币种最小单位小数位（默认 2，如 JPY=0 / KWD=3）
	minorUnit := int32(2)
	if l.svcCtx.CurrencyModel != nil {
		if cur, cErr := l.svcCtx.CurrencyModel.FindOneByCode(l.ctx, currency); cErr == nil && cur != nil && cur.MinorUnit >= 0 {
			minorUnit = int32(cur.MinorUnit)
		}
	}

	// 2. 加载该业务类型/国家/币种下所有启用中的通道产品档位
	products, err := l.svcCtx.ConfigCache.GetChannelProducts(l.ctx, int64(in.BizType), country, currency)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load channel products failed: %v", err)
	}
	if len(products) == 0 {
		return &pb.SelectRouteResp{}, nil
	}

	// 3. 关联通道主表（含 supported_countries / supported_currencies）与 MID 子商户账号组装候选池
	defaultDomains := l.svcCtx.ConfigCache.ResolveDefaultDomains(l.ctx, country)
	chCache := make(map[int64]*model.TChannel, len(products))
	accCache := make(map[int64]*model.TChannelAccount, len(products))
	pool := make([]router.ProductCandidate, 0, len(products))

	for _, prod := range products {
		ch, ok := chCache[prod.ChannelId]
		if !ok {
			loaded, cErr := l.svcCtx.ChannelModel.FindOne(l.ctx, prod.ChannelId)
			if cErr != nil {
				if errors.Is(cErr, model.ErrNotFound) {
					chCache[prod.ChannelId] = nil
					continue
				}
				return nil, status.Errorf(codes.Internal, "load channel %d failed: %v", prod.ChannelId, cErr)
			}
			ch = loaded
			chCache[prod.ChannelId] = ch
		}
		if ch == nil {
			continue
		}

		acc, ok := accCache[prod.ChannelAccountId]
		if !ok {
			loaded, aErr := l.svcCtx.AccountModel.FindOne(l.ctx, prod.ChannelAccountId)
			if aErr != nil {
				if errors.Is(aErr, model.ErrNotFound) {
					accCache[prod.ChannelAccountId] = nil
					continue
				}
				return nil, status.Errorf(codes.Internal, "load channel account %d failed: %v", prod.ChannelAccountId, aErr)
			}
			acc = loaded
			accCache[prod.ChannelAccountId] = acc
		}
		if acc == nil {
			continue
		}

		pool = append(pool, router.ProductCandidate{
			ProductID:                prod.Id,
			ProductCode:              prod.ProductCode,
			ProductName:              prod.ProductName,
			ProductPriority:          prod.Priority,
			AccountID:                acc.Id,
			ChannelCode:              ch.ChannelCode,
			AccountCode:              acc.AccountCode,
			AdapterCode:              ch.AdapterCode,
			CallbackDomain:           svc.ResolveDomain(ch.CallbackDomain, defaultDomains.CallbackDomain),
			ReturnDomain:             svc.ResolveDomain(ch.ReturnDomain, defaultDomains.ReturnDomain),
			SupportPartialAutoRefund: ch.SupportPartialAutoRefund == 1,
			SupportedCountriesCSV:    ch.SupportedCountries,
			SupportedCurrenciesCSV:   ch.SupportedCurrencies,
			MethodCode:               prod.MethodCode,
			CountryCode:              prod.CountryCode,
			Currency:                 prod.Currency,
			MinAmount:                prod.MinAmount,
			MaxAmount:                prod.MaxAmount,
			FixedAmountsCSV:          prod.FixedAmounts,
			DefaultWeight:            acc.Weight,
			ChannelEnabled:           ch.Status == 1,
			AccountEnabled:           acc.Status == 1,
			ProductEnabled:           prod.Status == 1,
		})
	}
	if len(pool) == 0 {
		return &pb.SelectRouteResp{}, nil
	}

	// 4. 从热更新二级缓存加载「商户 + 所属商户组 + 代理链」全部生效策略
	policies, err := l.loadScopedPolicies(int64(in.BizType), in.MerchantId, in.GroupIds, in.AgentChain)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load scoped channel policies failed: %v", err)
	}

	// 5. 加载启用中的路由规则及其候选目标池
	ruleRows, err := l.svcCtx.ConfigCache.GetRouteRules(l.ctx, int64(in.BizType), country, currency)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load route rules failed: %v", err)
	}
	rules := make([]router.RouteRuleSpec, 0, len(ruleRows))
	for _, rw := range ruleRows {
		targets := make([]router.RouteRuleTargetSpec, 0, len(rw.Targets))
		for _, t := range rw.Targets {
			targets = append(targets, router.RouteRuleTargetSpec{
				ProductID:   t.ChannelProductId,
				AccountID:   t.ChannelAccountId,
				ChannelCode: t.ChannelCode,
				Weight:      t.Weight,
				Sort:        t.Sort,
			})
		}
		rules = append(rules, router.RouteRuleSpec{
			RuleCode:       rw.Rule.RuleCode,
			TargetType:     rw.Rule.TargetType,
			TargetID:       rw.Rule.TargetId,
			MethodCode:     rw.Rule.MethodCode,
			CountryCode:    rw.Rule.CountryCode,
			Currency:       rw.Rule.Currency,
			CardBINPrefix:  rw.Rule.CardBinPrefix,
			MinAmount:      rw.Rule.MinAmount,
			MaxAmount:      rw.Rule.MaxAmount,
			EnableFailover: rw.Rule.EnableFailover == 1,
			Priority:       rw.Rule.Priority,
			Targets:        targets,
		})
	}

	// 6. 执行纯内存分级继承与多档位选路排序
	selected := router.EvaluateRoute(router.RouteInput{
		BizType:         in.BizType,
		MerchantID:      in.MerchantId,
		GroupIDs:        in.GroupIds,
		AgentChain:      in.AgentChain,
		MethodCode:      in.MethodCode,
		CountryCode:     country,
		Currency:        currency,
		Amount:          amount,
		CardBIN:         in.CardBin,
		ExcludeChannels: in.ExcludeChannels,
	}, pool, policies, rules)

	out := make([]*pb.RouteCandidate, 0, len(selected))
	for _, s := range selected {
		out = append(out, &pb.RouteCandidate{
			ChannelCode:              s.ChannelCode,
			AccountCode:              s.AccountCode,
			AdapterCode:              s.AdapterCode,
			CallbackDomain:           s.CallbackDomain,
			ReturnDomain:             s.ReturnDomain,
			SupportPartialAutoRefund: s.SupportPartialAutoRefund,
			AllowFailover:            s.AllowFailover,
			MinorUnit:                minorUnit,
			ProductId:                uint64(s.ProductID),
			ProductCode:              s.ProductCode,
			ProductName:              s.ProductName,
			PolicyScope:              s.PolicyScope,
		})
	}
	return &pb.SelectRouteResp{Candidates: out}, nil
}

func (l *SelectRouteLogic) loadScopedPolicies(bizType int64, merchantID uint64, groupIDs, agentChain []uint64) ([]router.MerchantPolicy, error) {
	var out []router.MerchantPolicy
	appendTarget := func(targetType int64, targetID uint64) error {
		if targetID == 0 {
			return nil
		}
		rows, err := l.svcCtx.ConfigCache.GetTargetPolicies(l.ctx, targetType, targetID, bizType)
		if err != nil && !errors.Is(err, sqlx.ErrNotFound) && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		for _, p := range rows {
			out = append(out, router.MerchantPolicy{
				TargetType:       p.TargetType,
				TargetID:         uint64(p.TargetId),
				ChannelProductID: p.ChannelProductId,
				ChannelCode:      p.ChannelCode,
				ChannelAccountID: p.ChannelAccountId,
				MethodCode:       p.MethodCode,
				Currency:         p.Currency,
				PolicyType:       p.PolicyType,
				AllowFailover:    p.AllowFailover == 1,
				WeightOverride:   p.WeightOverride,
			})
		}
		return nil
	}

	if err := appendTarget(router.PolicyTargetMerchant, merchantID); err != nil {
		return nil, err
	}
	for _, gid := range dedupUint64(groupIDs) {
		if err := appendTarget(router.PolicyTargetGroup, gid); err != nil {
			return nil, err
		}
	}
	for _, aid := range dedupUint64(agentChain) {
		if err := appendTarget(router.PolicyTargetAgent, aid); err != nil {
			return nil, err
		}
	}
	return out, nil
}
