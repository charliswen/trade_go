package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/governor"
	"trade_go/app/channel/model"
	"trade_go/app/channel/router"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/mask"
	"trade_go/pkg/payutil"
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
	simRes, minorUnit, err := l.evaluateRouteCore(in, time.Now().UTC(), false)
	if err != nil {
		return nil, err
	}
	out := make([]*pb.RouteCandidate, 0, len(simRes.Candidates))
	for _, s := range simRes.Candidates {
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
			MaxFailoverRetries:       s.MaxFailoverRetries,
			MatchedPolicyCode:        s.MatchedPolicyCode,
			MatchedRuleCode:          s.MatchedRuleCode,
			CheckoutDomain:           s.CheckoutDomain,
			ChannelAccountId:         uint64(s.AccountID),
		})
	}
	return &pb.SelectRouteResp{Candidates: out}, nil
}

// evaluateRouteCore 为真实选路（dryRun=false）与无副作用模拟演练（dryRun=true）提供统一裁决核心。
func (l *SelectRouteLogic) evaluateRouteCore(in *pb.SelectRouteReq, evalTime time.Time, dryRun bool) (router.RouteSimulationResult, int32, error) {
	if in.BizType != 1 && in.BizType != 2 {
		return router.RouteSimulationResult{}, 0, status.Error(codes.InvalidArgument, "biz_type must be 1 (payin) or 2 (payout)")
	}
	currency := payutil.NormalizeCurrencyCode(in.Currency)
	if currency == "" {
		return router.RouteSimulationResult{}, 0, status.Errorf(codes.InvalidArgument, "valid ISO 4217 currency is required, got %q", in.Currency)
	}
	country := ""
	if strings.TrimSpace(in.CountryCode) != "" {
		country = payutil.NormalizeCountryCode(in.CountryCode)
		if country == "" {
			return router.RouteSimulationResult{}, 0, status.Errorf(codes.InvalidArgument, "invalid country_code %q", in.CountryCode)
		}
	}
	amount, err := parseOptionalDecimal(in.Amount)
	if err != nil || amount.IsNegative() {
		return router.RouteSimulationResult{}, 0, status.Errorf(codes.InvalidArgument, "invalid amount %q", in.Amount)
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
		return router.RouteSimulationResult{}, minorUnit, status.Errorf(codes.Internal, "load channel products failed: %v", err)
	}
	if len(products) == 0 {
		return router.RouteSimulationResult{}, minorUnit, nil
	}

	// 3. 关联通道主表、MID 子商户账号，并评估定时维护窗口、滑动窗口熔断、日/月限额与实时余额指标
	now := evalTime.UTC()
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
				return router.RouteSimulationResult{}, minorUnit, status.Errorf(codes.Internal, "load channel %d failed: %v", prod.ChannelId, cErr)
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
				return router.RouteSimulationResult{}, minorUnit, status.Errorf(codes.Internal, "load channel account %d failed: %v", prod.ChannelAccountId, aErr)
			}
			acc = loaded
			accCache[prod.ChannelAccountId] = acc
		}
		if acc == nil {
			continue
		}

		// 3.0.1 三方能力交集校验（通道 ∩ 适配器 ∩ 具体支付方式）
		scopeBlocked := false
		scopeReason := ""
		meta := lookupAdapterMetadata(l.svcCtx.Adapters, ch.AdapterCode)
		if scopeErr := router.ValidateProductScope(
			buildProductScopeConstraints(ch, meta, int64(in.BizType), prod.MethodCode),
			country,
			currency,
		); scopeErr != nil {
			scopeBlocked = true
			scopeReason = scopeErr.Error()
		}

		// 3.1 定时维护/营业窗口评估（自动处理 IANA 时区与跨午夜）
		var scheduleDegradeWeight *int64
		offHoursBlocked := false
		offHoursReason := ""
		if len(scheduleSpecs) > 0 {
			sDec := governor.EvaluateCandidateSchedules(now, scheduleSpecs, ch.Id, acc.Id, prod.Id)
			if sDec.Blocked {
				offHoursBlocked = true
				offHoursReason = "命中维护停用窗口或非营业时段"
				if len(sDec.MatchedCodes) > 0 {
					offHoursReason = fmt.Sprintf("命中计划窗口 %s", strings.Join(sDec.MatchedCodes, ","))
				}
			}
			if sDec.DegradeWeight != nil {
				w := *sDec.DegradeWeight
				scheduleDegradeWeight = &w
			}
		}

		// 3.2 滑动窗口自动熔断与实时观测指标（dryRun=true 时只读 Snapshot，避免消耗半开探活配额）
		succRate := decimal.NewFromInt(1)
		var sampleCount, avgLatencyMs, consecFails int64
		var circuitDegradeWeight *int64
		circuitOpen := false
		circuitReason := ""
		if l.svcCtx.CircuitBreaker != nil {
			snap := l.svcCtx.CircuitBreaker.Snapshot(int64(in.BizType), ch.ChannelCode, acc.Id)
			sampleCount = snap.SampleCount
			avgLatencyMs = snap.AvgLatencyMs
			consecFails = snap.ConsecFails
			if snap.SampleCount > 0 {
				succRate = snap.SuccessRate
			}
			if dryRun {
				if snap.State == governor.CircuitOpen && snap.ActionType == governor.CircuitActionOpen {
					circuitOpen = true
					circuitReason = snap.Reason
				} else if (snap.State == governor.CircuitOpen || snap.State == governor.CircuitHalfOpen) && snap.ActionType == governor.CircuitActionDegrade {
					w := snap.DegradeWeight
					circuitDegradeWeight = &w
				}
			} else {
				cDec := l.svcCtx.CircuitBreaker.Evaluate(int64(in.BizType), ch.ChannelCode, acc.Id)
				if cDec.Transition != nil && l.svcCtx.AuditLogModel != nil {
					trSnap, _ := json.Marshal(map[string]any{
						"biz_type":           cDec.Transition.BizType,
						"channel_code":       cDec.Transition.ChannelCode,
						"channel_account_id": cDec.Transition.AccountID,
						"currency":           currency,
						"from_state":         cDec.Transition.FromState,
						"to_state":           cDec.Transition.ToState,
						"rule_code":          cDec.Transition.RuleCode,
						"success_rate":       cDec.Transition.SuccessRate.String(),
						"sample_count":       cDec.Transition.SampleCount,
					})
					_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
						TargetType:    5,
						TargetId:      acc.Id,
						ChannelCode:   ch.ChannelCode,
						Action:        "CIRCUIT_HALF_OPEN",
						AfterData:     nullString(string(trSnap)),
						TriggerSource: 1, // 1: 系统自动触发
						Reason:        cDec.Transition.Reason,
					})
				}
				if cDec.Blocked {
					circuitOpen = true
					circuitReason = cDec.Reason
				}
				if cDec.DegradeWeight != nil {
					w := *cDec.DegradeWeight
					circuitDegradeWeight = &w
				}
			}
		}

		// 3.3 账号与产品日/月限额实时校验
		limitExceeded := false
		limitReason := ""
		if l.svcCtx.QuotaTracker != nil && (acc.DailyLimit.IsPositive() || acc.MonthlyLimit.IsPositive()) {
			okLimit, qReason, qErr := l.svcCtx.QuotaTracker.CheckLimits(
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
				limitExceeded = true
				limitReason = fmt.Sprintf("MID 账号日/月限额已满 (%s)", qReason)
			}
		}
		if !limitExceeded && l.svcCtx.QuotaTracker != nil && prod.DailyLimit.IsPositive() {
			okLimit, qReason, qErr := l.svcCtx.QuotaTracker.CheckLimits(
				l.ctx,
				governor.QuotaScopeProduct,
				prod.Id,
				acc.LimitTimezone,
				prod.DailyLimit,
				decimal.Zero,
				amount,
			)
			if qErr != nil {
				l.Errorf("check product quota failed (degraded allow): product=%s err=%v", prod.ProductCode, qErr)
			} else if !okLimit {
				limitExceeded = true
				limitReason = fmt.Sprintf("产品单日限额已满 (%s)", qReason)
			}
		}

		// 3.3.1 实时余额查询 + 水位轮循评估（代收水位、代付水位/余额不足、高水位优先消水）
		drainPriority := false
		lowBalanceBlocked := false
		lowBalanceReason := ""
		hasBal := false
		availBal := decimal.Zero
		needBalance := in.BizType == 2 || acc.PollingMin.IsPositive() || acc.PollingMax.IsPositive() ||
			acc.PollingRoundLimit.IsPositive() || acc.PollingForceDrain == 1 || drainingLinkedPayoutIDs[acc.Id]
		if needBalance {
			balRow, loaded := balCache[acc.Id]
			if !loaded {
				if l.svcCtx.BalanceModel != nil {
					if b, bErr := l.svcCtx.BalanceModel.FindOneByChannelAccountIdCurrency(l.ctx, acc.Id, currency); bErr == nil {
						balRow = b
					}
				}
				balCache[acc.Id] = balRow
			}
			if balRow != nil && balRow.LastQueryStatus == 1 {
				hasBal = true
				availBal = balRow.AvailableBalance
			}
			if acc.PollingMin.IsPositive() || acc.PollingMax.IsPositive() || acc.PollingRoundLimit.IsPositive() ||
				acc.PollingForceDrain == 1 || drainingLinkedPayoutIDs[acc.Id] {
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
					availBal,
					amount,
					decimal.Zero,
					drainingLinkedPayoutIDs[acc.Id],
				)
				if pDec.SkipPayin || pDec.SkipPayout {
					lowBalanceBlocked = true
					lowBalanceReason = "超出账号余额水位轮循限制"
				}
				drainPriority = pDec.PreferDrainPayout
			}
			if !lowBalanceBlocked && in.BizType == 2 && hasBal && amount.IsPositive() && availBal.LessThan(amount) {
				lowBalanceBlocked = true
				lowBalanceReason = fmt.Sprintf("通道可用余额 %s 不足支付 %s", availBal.StringFixed(2), amount.StringFixed(2))
			}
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

		// 产品级权重优先（越大占比越高）；未配置时回落至子商户账号默认权重
		defaultWeight := prod.Weight
		if defaultWeight <= 0 {
			defaultWeight = acc.Weight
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
			CheckoutDomain:           svc.ResolveDomain(ch.CheckoutDomain, defaultDomains.CheckoutDomain),
			SupportPartialAutoRefund: ch.SupportPartialAutoRefund == 1,
			SupportedCountriesCSV:    ch.SupportedCountries,
			SupportedCurrenciesCSV:   ch.SupportedCurrencies,
			MethodCode:               prod.MethodCode,
			CountryCode:              prod.CountryCode,
			Currency:                 prod.Currency,
			MinAmount:                prod.MinAmount,
			MaxAmount:                prod.MaxAmount,
			FixedAmountsCSV:          prod.FixedAmounts,
			DefaultWeight:            defaultWeight,
			ScheduleDegradeWeight:    scheduleDegradeWeight,
			CircuitDegradeWeight:     circuitDegradeWeight,
			EstimatedFee:             estimatedFee,
			SuccessRate:              succRate,
			SampleCount:              sampleCount,
			AvgLatencyMs:             avgLatencyMs,
			ConsecFails:              consecFails,
			AvailableBalance:         availBal,
			HasBalance:               hasBal,
			CircuitOpen:              circuitOpen,
			CircuitReason:            circuitReason,
			LimitExceeded:            limitExceeded,
			LimitReason:              limitReason,
			OffHoursBlocked:          offHoursBlocked,
			OffHoursReason:           offHoursReason,
			LowBalanceBlocked:        lowBalanceBlocked,
			LowBalanceReason:         lowBalanceReason,
			ScopeBlocked:             scopeBlocked,
			ScopeReason:              scopeReason,
			DrainPriority:            drainPriority,
			ChannelEnabled:           ch.Status == 1,
			AccountEnabled:           acc.Status == 1,
			ProductEnabled:           prod.Status == 1,
		})
	}
	if len(pool) == 0 {
		return router.RouteSimulationResult{}, minorUnit, nil
	}

	// 4. 从热更新二级缓存加载「商户 + 所属商户组 + 代理链」全部生效策略
	policies, err := l.loadScopedPolicies(int64(in.BizType), in.MerchantId, in.GroupIds, in.AgentChain)
	if err != nil {
		return router.RouteSimulationResult{}, minorUnit, status.Errorf(codes.Internal, "load scoped channel policies failed: %v", err)
	}

	// 5. 加载启用中的独立路由规则（policy_id=0），自动过滤受计划窗口暂停的规则
	ruleRows, err := l.svcCtx.ConfigCache.GetRouteRules(l.ctx, int64(in.BizType), country, currency)
	if err != nil {
		return router.RouteSimulationResult{}, minorUnit, status.Errorf(codes.Internal, "load route rules failed: %v", err)
	}
	rules := convertRouteRuleSpecs(ruleRows, scheduleSpecs, now)

	// 6. 加载当前业务方向+币种下的路由策略模板与商户组绑定关系
	policyRows, err := l.svcCtx.ConfigCache.GetRoutePolicies(l.ctx, int64(in.BizType), currency)
	if err != nil {
		return router.RouteSimulationResult{}, minorUnit, status.Errorf(codes.Internal, "load route policies failed: %v", err)
	}
	routePolicies := make([]router.RoutePolicySpec, 0, len(policyRows))
	for _, pr := range policyRows {
		routePolicies = append(routePolicies, router.RoutePolicySpec{
			PolicyID:           pr.Policy.Id,
			PolicyCode:         pr.Policy.PolicyCode,
			PolicyName:         pr.Policy.PolicyName,
			BizType:            pr.Policy.BizType,
			Currency:           pr.Policy.Currency,
			IsDefault:          pr.Policy.IsDefault == 1,
			CheckProductScope:  pr.Policy.CheckProductScope == 1,
			SkipOpenCB:         pr.Policy.SkipOpenCb == 1,
			SkipLimitExceeded:  pr.Policy.SkipLimitExceeded == 1,
			SkipOffHours:       pr.Policy.SkipOffHours == 1,
			SkipLowBalance:     pr.Policy.SkipLowBalance == 1,
			PreferDrainPayout:  pr.Policy.PreferDrainPayout == 1,
			AutoFailover:       pr.Policy.AutoFailover == 1,
			MaxFailoverRetries: int32(pr.Policy.MaxFailoverRetries),
			Status:             pr.Policy.Status,
			Description:        pr.Policy.Description,
			Rules:              convertRouteRuleSpecs(pr.Rules, scheduleSpecs, now),
		})
	}

	bindingRows, err := l.svcCtx.ConfigCache.GetRoutePolicyBindings(l.ctx, int64(in.BizType), currency)
	if err != nil {
		return router.RouteSimulationResult{}, minorUnit, status.Errorf(codes.Internal, "load route policy bindings failed: %v", err)
	}
	groupBindings := make([]router.RoutePolicyBindingSpec, 0, len(bindingRows))
	for _, b := range bindingRows {
		groupBindings = append(groupBindings, router.RoutePolicyBindingSpec{
			BindingID: b.Id,
			GroupID:   b.GroupId,
			BizType:   b.BizType,
			Currency:  b.Currency,
			PolicyID:  b.PolicyId,
			Priority:  b.Priority,
			Status:    b.Status,
		})
	}

	// PCI 防护：若调用方误传超过 8 位数字的卡号片段（疑似 PAN），在进入路由与链路日志前强制截断为前 6 位 BIN
	cardBIN := strings.TrimSpace(in.CardBin)
	if countASCIIDigits(cardBIN) > 8 {
		cardBIN = mask.TruncateCardBIN(cardBIN)
	}

	// 7. 执行原型完整 4 级裁决 + 8 种调度策略算法
	simRes := router.EvaluateRouteWithPolicy(router.RouteInput{
		BizType:         in.BizType,
		MerchantID:      in.MerchantId,
		AppID:           in.AppId,
		GroupIDs:        in.GroupIds,
		AgentChain:      in.AgentChain,
		MethodCode:      in.MethodCode,
		CountryCode:     country,
		Currency:        currency,
		MCC:             strings.TrimSpace(in.Mcc),
		Amount:          amount,
		CardBIN:         cardBIN,
		ExcludeChannels: in.ExcludeChannels,
	}, pool, policies, rules, routePolicies, groupBindings, l.svcCtx.DispatchState, dryRun)

	// 若本次为级联容灾切备选路（ExcludeChannels 非空）且成功命中备通道，写入路由切换事件留痕
	if !dryRun && len(in.ExcludeChannels) > 0 && len(simRes.Candidates) > 0 && l.svcCtx.AuditLogModel != nil {
		chosen := simRes.Candidates[0]
		evSnap, _ := json.Marshal(map[string]any{
			"biz_type":          in.BizType,
			"merchant_id":       in.MerchantId,
			"method_code":       in.MethodCode,
			"currency":          currency,
			"excluded_channels": in.ExcludeChannels,
			"selected_channel":  chosen.ChannelCode,
			"selected_account":  chosen.AccountCode,
			"selected_product":  chosen.ProductCode,
			"policy_code":       chosen.MatchedPolicyCode,
			"rule_code":         chosen.MatchedRuleCode,
		})
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      chosen.ProductID,
			ChannelCode:   chosen.ChannelCode,
			Action:        "ROUTE_FAILOVER",
			AfterData:     nullString(string(evSnap)),
			TriggerSource: 1, // 1: 系统自动切备
			Reason:        fmt.Sprintf("exclude=%s -> selected=%s(%s)", strings.Join(in.ExcludeChannels, ","), chosen.ChannelCode, chosen.ProductCode),
		})
	}

	return simRes, minorUnit, nil
}

func convertRouteRuleSpecs(ruleRows []svc.RouteRuleWithTargets, scheduleSpecs []governor.ScheduleSpec, now time.Time) []router.RouteRuleSpec {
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
			RuleID:          rw.Rule.Id,
			RuleCode:        rw.Rule.RuleCode,
			RuleName:        rw.Rule.RuleName,
			PolicyID:        rw.Rule.PolicyId,
			TargetType:      rw.Rule.TargetType,
			TargetID:        rw.Rule.TargetId,
			MethodCode:      rw.Rule.MethodCode,
			CountryCode:     rw.Rule.CountryCode,
			Currency:        rw.Rule.Currency,
			MCC:             rw.Rule.Mcc,
			CardBINPrefix:   rw.Rule.CardBinPrefix,
			MinAmount:       rw.Rule.MinAmount,
			MaxAmount:       rw.Rule.MaxAmount,
			Strategy:        rw.Rule.Strategy,
			EnableFailover:  rw.Rule.EnableFailover == 1,
			CustomCbRate:    rw.Rule.CustomCbRate,
			ConsecSwitchCnt: rw.Rule.ConsecSwitchCnt,
			Priority:        rw.Rule.Priority,
			Targets:         targets,
		})
	}
	return rules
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

// countASCIIDigits 统计字符串中的 ASCII 数字个数，用于拦截超长卡号片段以符合 PCI BIN 截断规范。
func countASCIIDigits(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			n++
		}
	}
	return n
}
