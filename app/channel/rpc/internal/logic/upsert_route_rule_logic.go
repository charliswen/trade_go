package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/router"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/app/channel/validation"
	"trade_go/pkg/payutil"
)

// UpsertRouteRuleLogic 负责在单个数据库事务内新增或更新路由规则及其目标通道池，并广播全集群热更新。
type UpsertRouteRuleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertRouteRuleLogic 创建路由规则写入处理器。
func NewUpsertRouteRuleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertRouteRuleLogic {
	return &UpsertRouteRuleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertRouteRule 原子写入 t_route_rule 与 t_route_rule_target，并主动淘汰路由二级缓存。
func (l *UpsertRouteRuleLogic) UpsertRouteRule(in *pb.UpsertRouteRuleReq) (*pb.UpsertRouteRuleResp, error) {
	ruleCode := strings.TrimSpace(in.RuleCode)
	ruleName := strings.TrimSpace(in.RuleName)
	if ruleCode == "" || ruleName == "" {
		return nil, status.Error(codes.InvalidArgument, "rule_code and rule_name are required")
	}
	if in.BizType != 1 && in.BizType != 2 {
		return nil, status.Error(codes.InvalidArgument, "biz_type must be 1 (payin) or 2 (payout)")
	}
	targetType := int64(in.TargetType)
	if targetType <= 0 {
		targetType = 1 // 默认全局
	}
	if targetType < 1 || targetType > 4 {
		return nil, status.Error(codes.InvalidArgument, "target_type must be 1..4")
	}
	if targetType > 1 && in.TargetId == 0 {
		return nil, status.Error(codes.InvalidArgument, "target_id is required when target_type > 1")
	}

	country := ""
	if s := strings.TrimSpace(in.CountryCode); s != "" {
		country = payutil.NormalizeCountryCode(s)
		if country == "" {
			return nil, status.Errorf(codes.InvalidArgument, "invalid country_code %q", s)
		}
	}
	currency := ""
	if s := strings.TrimSpace(in.Currency); s != "" {
		currency = payutil.NormalizeCurrencyCode(s)
		if currency == "" {
			return nil, status.Errorf(codes.InvalidArgument, "invalid currency %q", s)
		}
	}

	minAmt, err := parseOptionalDecimal(in.MinAmount)
	if err != nil || minAmt.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid min_amount %q", in.MinAmount)
	}
	maxAmt, err := parseOptionalDecimal(in.MaxAmount)
	if err != nil || maxAmt.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid max_amount %q", in.MaxAmount)
	}
	if maxAmt.IsPositive() && minAmt.GreaterThan(maxAmt) {
		return nil, status.Error(codes.InvalidArgument, "min_amount cannot exceed max_amount")
	}

	customCbRate, err := parseOptionalDecimal(in.CustomCbRate)
	if err != nil || customCbRate.IsNegative() || customCbRate.GreaterThan(decimal.NewFromInt(1)) {
		return nil, status.Errorf(codes.InvalidArgument, "invalid custom_cb_rate %q (expect 0..1)", in.CustomCbRate)
	}
	consecCnt := in.ConsecSwitchCnt
	if consecCnt <= 0 {
		consecCnt = 3
	}

	strategy := int64(in.Strategy)
	if strategy < router.RouteStrategyPriority || strategy > router.RouteStrategyBalanceFirst {
		strategy = router.RouteStrategyPriority
	}
	prio := in.Priority
	if prio <= 0 {
		prio = 100
	}
	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}

	// 预先校验并补齐每个目标池条目的 channel_account_id 与 channel_code
	resolvedTargets := make([]model.TRouteRuleTarget, 0, len(in.Targets))
	seenProd := make(map[int64]struct{}, len(in.Targets))
	for idx, t := range in.Targets {
		if t.ChannelProductId == 0 {
			return nil, status.Errorf(codes.InvalidArgument, "targets[%d].channel_product_id is required", idx)
		}
		prodID := int64(t.ChannelProductId)
		if _, dup := seenProd[prodID]; dup {
			return nil, status.Errorf(codes.InvalidArgument, "duplicate channel_product_id %d in targets", prodID)
		}
		seenProd[prodID] = struct{}{}

		accID := int64(t.ChannelAccountId)
		chCode := strings.TrimSpace(t.ChannelCode)
		if l.svcCtx.ProductModel != nil {
			prod, pErr := l.svcCtx.ProductModel.FindOne(l.ctx, prodID)
			if pErr != nil {
				if errors.Is(pErr, model.ErrNotFound) {
					return nil, status.Errorf(codes.NotFound, "channel_product_id %d not found", prodID)
				}
				return nil, status.Errorf(codes.Internal, "query channel product %d failed: %v", prodID, pErr)
			}
			if prod.BizType != int64(in.BizType) {
				return nil, status.Errorf(codes.InvalidArgument, "product %d biz_type mismatch", prodID)
			}
			accID = prod.ChannelAccountId
			chCode = prod.ChannelCode
		}
		w := t.Weight
		if strategy != router.RouteStrategyWeighted && w <= 0 {
			w = 100
		}
		sortOrd := t.Sort
		if sortOrd <= 0 {
			sortOrd = int64(idx + 1)
		}
		tSt := int64(t.Status)
		if tSt != 1 && tSt != 2 {
			tSt = 1
		}
		resolvedTargets = append(resolvedTargets, model.TRouteRuleTarget{
			ChannelProductId: prodID,
			ChannelAccountId: accID,
			ChannelCode:      chCode,
			Weight:           w,
			Sort:             sortOrd,
			Status:           tSt,
		})
	}
	if err := validation.ValidateWeightedTargets(strategy, resolvedTargets, ruleCode); err != nil {
		return nil, err
	}

	existing, findErr := l.svcCtx.RouteRuleModel.FindOneByRuleCode(l.ctx, ruleCode)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query route rule %q failed: %v", ruleCode, findErr)
	}

	cardBinPrefix := strings.TrimSpace(in.CardBinPrefix)
	if countASCIIDigits(cardBinPrefix) > 8 || len(cardBinPrefix) > 16 {
		return nil, status.Error(codes.InvalidArgument, "card_bin_prefix exceeds PCI BIN length limit (max 8 digits)")
	}

	row := &model.TRouteRule{
		RuleCode:        ruleCode,
		RuleName:        ruleName,
		PolicyId:        int64(in.PolicyId),
		BizType:         int64(in.BizType),
		TargetType:      targetType,
		TargetId:        int64(in.TargetId),
		MethodCode:      strings.ToUpper(strings.TrimSpace(in.MethodCode)),
		CountryCode:     country,
		Currency:        currency,
		Mcc:             strings.TrimSpace(in.Mcc),
		CardBinPrefix:   cardBinPrefix,
		MinAmount:       minAmt,
		MaxAmount:       maxAmt,
		Strategy:        strategy,
		EnableFailover:  boolToInt64(in.EnableFailover),
		CustomCbRate:    customCbRate,
		ConsecSwitchCnt: consecCnt,
		Priority:        prio,
		Status:          st,
		Remark:          strings.TrimSpace(in.Remark),
	}

	action := "CREATE"
	var beforeSnap string
	if existing == nil {
		res, err := l.svcCtx.RouteRuleModel.Insert(l.ctx, row)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert route rule %q failed: %v", ruleCode, err)
		}
		if id, err := res.LastInsertId(); err == nil {
			row.Id = id
		}
	} else {
		action = "UPDATE"
		if b, err := json.Marshal(existing); err == nil {
			beforeSnap = string(b)
		}
		row.Id = existing.Id
		if err := l.svcCtx.RouteRuleModel.Update(l.ctx, row); err != nil {
			return nil, status.Errorf(codes.Internal, "update route rule %q failed: %v", ruleCode, err)
		}
	}

	// 原子替换该规则关联的候选通道目标池，确保目标集合与排序强一致
	err = l.svcCtx.DB.TransactCtx(l.ctx, func(txCtx context.Context, session sqlx.Session) error {
		if _, err := session.ExecCtx(txCtx, "DELETE FROM `t_route_rule_target` WHERE `rule_id` = ?", row.Id); err != nil {
			return err
		}
		const insTarget = "INSERT INTO `t_route_rule_target` (`rule_id`,`channel_product_id`,`channel_account_id`,`channel_code`,`weight`,`sort`,`status`) VALUES (?,?,?,?,?,?,?)"
		for i := range resolvedTargets {
			resolvedTargets[i].RuleId = row.Id
			res, err := session.ExecCtx(txCtx, insTarget,
				row.Id,
				resolvedTargets[i].ChannelProductId,
				resolvedTargets[i].ChannelAccountId,
				resolvedTargets[i].ChannelCode,
				resolvedTargets[i].Weight,
				resolvedTargets[i].Sort,
				resolvedTargets[i].Status,
			)
			if err != nil {
				return err
			}
			if tid, err := res.LastInsertId(); err == nil {
				resolvedTargets[i].Id = tid
			}
		}
		return nil
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "replace targets for route rule %q failed: %v", ruleCode, err)
	}

	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateRoutes(l.ctx, row.BizType, country, currency, "upsert_route_rule:"+ruleCode)
		if existing != nil && (existing.CountryCode != country || existing.Currency != currency) {
			_ = l.svcCtx.ConfigCache.InvalidateRoutes(l.ctx, existing.BizType, existing.CountryCode, existing.Currency, "upsert_route_rule_old:"+ruleCode)
		}
	}

	if l.svcCtx.AuditLogModel != nil {
		afterBytes, _ := json.Marshal(map[string]any{"rule": row, "targets": resolvedTargets})
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      row.Id,
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(string(afterBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        row.Remark,
		})
	}

	if reloaded, err := l.svcCtx.RouteRuleModel.FindOneByRuleCode(l.ctx, ruleCode); err == nil && reloaded != nil {
		row = reloaded
	}
	return &pb.UpsertRouteRuleResp{
		Rule: buildRouteRuleInfo(row, resolvedTargets),
	}, nil
}
