package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/governor"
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

	// 3. 关联通道主表、MID 子商户账号，并叠加定时维护窗口、滑动窗口熔断与日/月限额过滤组装候选池
	now := time.Now().UTC()
	var scheduleSpecs []governor.ScheduleSpec
	if schedRows, sErr := l.svcCtx.ConfigCache.GetActiveSchedules(l.ctx); sErr == nil && len(schedRows) > 0 {
		scheduleSpecs = convertScheduleSpecs(schedRows)
	}

	defaultDomains := l.svcCtx.ConfigCache.ResolveDefaultDomains(l.ctx, country)
	chCache := make(map[int64]*model.TChannel, len(products))
	accCache := make(map[int64]*model.TChannelAccount, len(products))
	balCache := make(map[int64]*model.TChannelBalance, len(products))
	costSpecsCache := make(map[string][]governor.CostRuleSpec, 4)
	pool := make([]router.ProductCandidate, 0, len(products))

	// 预加载关联到代付账号的高水位代收账号集合（用于代付优先消水）
	drainingLinkedPayoutIDs := make(map[int64]bool)
	if in.BizType == 2 {
		drainingLinkedPayoutIDs = l.loadDrainingLinkedPayoutAccounts(currency)
	}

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

		// 3.1 定时维护/营业窗口校验（自动处理 IANA 时区与跨午夜）
		var forcedWeight *int64
		if len(scheduleSpecs) > 0 {
			sDec := governor.EvaluateCandidateSchedules(now, scheduleSpecs, ch.Id, acc.Id, prod.Id)
			if sDec.Blocked {
				continue
			}
			if sDec.DegradeWeight != nil {
				w := *sDec.DegradeWeight
				forcedWeight = &w
			}
		}

		// 3.2 滑动窗口自动熔断与半开探活检查
		succRate := decimal.NewFromInt(1)
		if l.svcCtx.CircuitBreaker != nil {
			cDec := l.svcCtx.CircuitBreaker.Evaluate(int64(in.BizType), ch.ChannelCode, acc.Id)
			if cDec.Blocked {
				continue
			}
			if cDec.DegradeWeight != nil {
				w := *cDec.DegradeWeight
				if forcedWeight == nil || w < *forcedWeight {
					forcedWeight = &w
				}
			}
			snap := l.svcCtx.CircuitBreaker.Snapshot(int64(in.BizType), ch.ChannelCode, acc.Id)
			if snap.SampleCount > 0 {
				succRate = snap.SuccessRate
			}
		}

		// 3.3 通道子商户账号日/月限额实时校验（按 account.LimitTimezone 切日/切月，超限自动切下一候选）
		if l.svcCtx.QuotaTracker != nil && (acc.DailyLimit.IsPositive() || acc.MonthlyLimit.IsPositive()) {
			okLimit, _, qErr := l.svcCtx.QuotaTracker.CheckLimits(
				l.ctx,
				governor.QuotaScopeAccount,
				acc.Id,
				acc.LimitTimezone,
				acc.DailyLimit,
				acc.MonthlyLimit,
				amount,
			)
			if qErr != nil {
				l.Errorf("check account quota failed (degraded allow): account=%s err=%v", acc.AccountCode, qErr)
			} else if !okLimit {
				continue
			}
		}

		// 3.3.1 余额水位轮循过滤与高水位优先代付消水调度（polling_min / polling_max / polling_force_drain / linked_payout_account_id）
		drainPriority := false
		if acc.PollingMin.IsPositive() || acc.PollingMax.IsPositive() || acc.PollingRoundLimit.IsPositive() ||
			acc.PollingForceDrain == 1 || drainingLinkedPayoutIDs[acc.Id] {
			balRow, loaded := balCache[acc.Id]
			if !loaded {
				if l.svcCtx.BalanceModel != nil {
					if b, bErr := l.svcCtx.BalanceModel.FindOneByChannelAccountIdCurrency(l.ctx, acc.Id, currency); bErr == nil {
						balRow = b
					}
				}
				balCache[acc.Id] = balRow
			}
			hasBal := balRow != nil && balRow.LastQueryStatus == 1
			avail := decimal.Zero
			if hasBal {
				avail = balRow.AvailableBalance
			}
			pDec := governor.EvaluateWaterLevelPolling(
				int64(in.BizType),
				governor.PollingAccountConfig{
					AccountID:             acc.Id,
					PollingMin:            acc.PollingMin,
					PollingMax:            acc.PollingMax,
					PollingRoundLimit:     acc.PollingRoundLimit,
					ForceDrain:            acc.PollingForceDrain == 1,
					LinkedPayoutAccountID: acc.LinkedPayoutAccountId,
				},
				hasBal,
				avail,
				amount,
				decimal.Zero,
				drainingLinkedPayoutIDs[acc.Id],
			)
			if pDec.SkipPayin || pDec.SkipPayout {
				continue
			}
			drainPriority = pDec.PreferDrainPayout
		}

		// 3.4 结合 t_channel_cost_rule 预估单笔渠道成本（供路由策略 3「成本最低优先」排序）
		estimatedFee := decimal.Zero
		if amount.IsPositive() {
			cSpecs, loaded := costSpecsCache[ch.ChannelCode]
			if !loaded {
				if cRows, cErr := l.svcCtx.ConfigCache.GetCostRules(l.ctx, ch.ChannelCode, int64(in.BizType)); cErr == nil {
					cSpecs = convertCostRuleSpecs(cRows)
				}
				costSpecsCache[ch.ChannelCode] = cSpecs
			}
			if len(cSpecs) > 0 {
				calc := governor.CalculateChannelCost(governor.CostCalcInput{
					ChannelCode:      ch.ChannelCode,
					ChannelAccountID: acc.Id,
					ChannelProductID: prod.Id,
					BizType:          int64(in.BizType),
					FeeScene:         governor.FeeSceneSuccessTx,
					IsCommercial:     -1,
					Currency:         currency,
					Amount:           amount,
					At:               now,
				}, cSpecs)
				if calc.Matched {
					estimatedFee = calc.FeeAmount
				}
			}
		}

		pool = append(pool, router.ProductCandidate{
			ChannelID:                ch.Id,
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
			ForcedWeight:             forcedWeight,
			EstimatedFee:             estimatedFee,
			SuccessRate:              succRate,
			DrainPriority:            drainPriority,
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

	// 5. 加载启用中的路由规则及其候选目标池（自动过滤受计划窗口暂停的路由规则）
	ruleRows, err := l.svcCtx.ConfigCache.GetRouteRules(l.ctx, int64(in.BizType), country, currency)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load route rules failed: %v", err)
	}
	rules := make([]router.RouteRuleSpec, 0, len(ruleRows))
	for _, rw := range ruleRows {
		if len(scheduleSpecs) > 0 && governor.IsRouteRuleBlockedBySchedules(now, scheduleSpecs, rw.Rule.Id) {
			continue
		}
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
			RuleID:         rw.Rule.Id,
			RuleCode:       rw.Rule.RuleCode,
			TargetType:     rw.Rule.TargetType,
			TargetID:       rw.Rule.TargetId,
			MethodCode:     rw.Rule.MethodCode,
			CountryCode:    rw.Rule.CountryCode,
			Currency:       rw.Rule.Currency,
			CardBINPrefix:  rw.Rule.CardBinPrefix,
			MinAmount:      rw.Rule.MinAmount,
			MaxAmount:      rw.Rule.MaxAmount,
			Strategy:       rw.Rule.Strategy,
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
			DrainPriority:            s.DrainPriority,
		})
	}
	return &pb.SelectRouteResp{Candidates: out}, nil
}

// loadDrainingLinkedPayoutAccounts 查询所有配置了 linked_payout_account_id > 0 且当前命中高水位/强消水的代收账号，
// 返回需要优先分配代付消水的代付账号 ID 集合。
func (l *SelectRouteLogic) loadDrainingLinkedPayoutAccounts(currency string) map[int64]bool {
	out := make(map[int64]bool)
	if l.svcCtx == nil || l.svcCtx.DB == nil {
		return out
	}
	const q = "SELECT `id`,`polling_min`,`polling_max`,`polling_round_limit`,`polling_force_drain`,`linked_payout_account_id` " +
		"FROM `t_channel_account` WHERE `status` = 1 AND `linked_payout_account_id` > 0"
	type linkedRow struct {
		ID                    int64           `db:"id"`
		PollingMin            decimal.Decimal `db:"polling_min"`
		PollingMax            decimal.Decimal `db:"polling_max"`
		PollingRoundLimit     decimal.Decimal `db:"polling_round_limit"`
		PollingForceDrain     int64           `db:"polling_force_drain"`
		LinkedPayoutAccountID int64           `db:"linked_payout_account_id"`
	}
	var rows []linkedRow
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q); err != nil || len(rows) == 0 {
		return out
	}
	for _, r := range rows {
		cfg := governor.PollingAccountConfig{
			AccountID:             r.ID,
			PollingMin:            r.PollingMin,
			PollingMax:            r.PollingMax,
			PollingRoundLimit:     r.PollingRoundLimit,
			ForceDrain:            r.PollingForceDrain == 1,
			LinkedPayoutAccountID: r.LinkedPayoutAccountID,
		}
		hasBal := false
		avail := decimal.Zero
		if !cfg.ForceDrain && cfg.PollingMax.IsPositive() && l.svcCtx.BalanceModel != nil {
			if b, err := l.svcCtx.BalanceModel.FindOneByChannelAccountIdCurrency(l.ctx, r.ID, currency); err == nil && b != nil && b.LastQueryStatus == 1 {
				hasBal = true
				avail = b.AvailableBalance
			}
		}
		if governor.IsAccountDraining(cfg, hasBal, avail) {
			out[r.LinkedPayoutAccountID] = true
		}
	}
	return out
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
