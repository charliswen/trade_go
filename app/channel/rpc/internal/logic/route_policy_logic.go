package logic

import (
	"context"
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

	"trade_go/app/channel/model"
	"trade_go/app/channel/router"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/payutil"
)

// ListRoutePoliciesLogic 查询路由策略模板及其子规则与目标通道池列表。
type ListRoutePoliciesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListRoutePoliciesLogic 创建路由策略模板查询处理器。
func NewListRoutePoliciesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListRoutePoliciesLogic {
	return &ListRoutePoliciesLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}

// ListRoutePolicies 返回符合筛选条件的路由策略模板及旗下产品路由规则明细。
func (l *ListRoutePoliciesLogic) ListRoutePolicies(in *pb.ListRoutePoliciesReq) (*pb.ListRoutePoliciesResp, error) {
	var (
		where []string
		args  []any
	)
	if in.BizType > 0 {
		where = append(where, "`biz_type` = ?")
		args = append(args, in.BizType)
	}
	if cur := payutil.NormalizeCurrencyCode(in.Currency); cur != "" {
		where = append(where, "`currency` = ?")
		args = append(args, cur)
	}
	if in.Status > 0 {
		where = append(where, "`status` = ?")
		args = append(args, in.Status)
	}

	qPol := "SELECT `id`,`policy_code`,`policy_name`,`biz_type`,`currency`,`is_default`,`check_product_scope`,`skip_open_cb`,`skip_limit_exceeded`," +
		"`skip_off_hours`,`skip_low_balance`,`prefer_drain_payout`,`auto_failover`,`max_failover_retries`,`status`,`description`,`created_at`,`updated_at` " +
		"FROM `t_route_policy`"
	if len(where) > 0 {
		qPol += " WHERE " + strings.Join(where, " AND ")
	}
	qPol += " ORDER BY `is_default` DESC, `id` DESC"

	var policies []model.TRoutePolicy
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &policies, qPol, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query route policies failed: %v", err)
	}

	const qRules = "SELECT `id`,`rule_code`,`rule_name`,`policy_id`,`biz_type`,`target_type`,`target_id`,`method_code`,`country_code`,`currency`," +
		"`mcc`,`card_bin_prefix`,`min_amount`,`max_amount`,`strategy`,`enable_failover`,`custom_cb_rate`,`consec_switch_cnt`,`priority`,`status`,`remark`,`created_at`,`updated_at` " +
		"FROM `t_route_rule` WHERE `policy_id` = ? ORDER BY `priority` ASC, `id` ASC"
	const qTargets = "SELECT `id`,`rule_id`,`channel_product_id`,`channel_account_id`,`channel_code`,`weight`,`sort`,`status`,`created_at`,`updated_at` " +
		"FROM `t_route_rule_target` WHERE `rule_id` = ? ORDER BY `sort` ASC, `id` ASC"

	items := make([]*pb.RoutePolicyInfo, 0, len(policies))
	for i := range policies {
		var rRows []model.TRouteRule
		if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rRows, qRules, policies[i].Id); err != nil {
			return nil, status.Errorf(codes.Internal, "query rules for policy %s failed: %v", policies[i].PolicyCode, err)
		}
		pbRules := make([]*pb.RouteRuleInfo, 0, len(rRows))
		for j := range rRows {
			var tRows []model.TRouteRuleTarget
			if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &tRows, qTargets, rRows[j].Id); err != nil {
				return nil, status.Errorf(codes.Internal, "query targets for rule %s failed: %v", rRows[j].RuleCode, err)
			}
			pbRules = append(pbRules, buildRouteRuleInfo(&rRows[j], tRows))
		}
		items = append(items, buildRoutePolicyInfo(&policies[i], pbRules))
	}
	return &pb.ListRoutePoliciesResp{Items: items}, nil
}

// UpsertRoutePolicyLogic 在单个事务内保存策略模板及其全部产品路由规则明细。
type UpsertRoutePolicyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertRoutePolicyLogic 创建路由策略模板保存处理器。
func NewUpsertRoutePolicyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertRoutePolicyLogic {
	return &UpsertRoutePolicyLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}

// UpsertRoutePolicy 原子保存 t_route_policy 与旗下 t_route_rule / t_route_rule_target，并自动维护同币种同方向默认模板唯一性。
func (l *UpsertRoutePolicyLogic) UpsertRoutePolicy(in *pb.UpsertRoutePolicyReq) (*pb.UpsertRoutePolicyResp, error) {
	policyName := strings.TrimSpace(in.PolicyName)
	if policyName == "" {
		return nil, status.Error(codes.InvalidArgument, "policy_name is required")
	}
	if in.BizType != 1 && in.BizType != 2 {
		return nil, status.Error(codes.InvalidArgument, "biz_type must be 1 (payin) or 2 (payout)")
	}
	currency := payutil.NormalizeCurrencyCode(in.Currency)
	if currency == "" {
		return nil, status.Errorf(codes.InvalidArgument, "valid ISO 4217 currency is required, got %q", in.Currency)
	}

	policyCode := strings.TrimSpace(in.PolicyCode)
	if policyCode == "" {
		bizTag := "PI"
		if in.BizType == 2 {
			bizTag = "PO"
		}
		policyCode = fmt.Sprintf("POL_%s_%s_%d", bizTag, currency, time.Now().UTC().UnixMilli()%1000000)
	}
	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}
	if in.IsDefault && st != 1 {
		return nil, status.Error(codes.FailedPrecondition, "默认兜底模板必须保持启用状态")
	}

	retries := int64(in.MaxFailoverRetries)
	if retries < 0 {
		retries = 0
	}
	if retries > 10 {
		retries = 10
	}

	// 预先校验子规则与候选通道池合法性，避免事务执行到一半失败
	type preparedRule struct {
		rule    model.TRouteRule
		targets []model.TRouteRuleTarget
	}
	prepared := make([]preparedRule, 0, len(in.Rules))
	for rIdx, r := range in.Rules {
		method := strings.ToUpper(strings.TrimSpace(r.MethodCode))
		if method == "" {
			return nil, status.Errorf(codes.InvalidArgument, "rules[%d].method_code is required", rIdx)
		}
		minAmt, err := parseOptionalDecimal(r.MinAmount)
		if err != nil || minAmt.IsNegative() {
			return nil, status.Errorf(codes.InvalidArgument, "rules[%d].min_amount invalid: %q", rIdx, r.MinAmount)
		}
		maxAmt, err := parseOptionalDecimal(r.MaxAmount)
		if err != nil || maxAmt.IsNegative() {
			return nil, status.Errorf(codes.InvalidArgument, "rules[%d].max_amount invalid: %q", rIdx, r.MaxAmount)
		}
		if maxAmt.IsPositive() && minAmt.GreaterThan(maxAmt) {
			return nil, status.Errorf(codes.InvalidArgument, "rules[%d] min_amount cannot exceed max_amount", rIdx)
		}
		customCb, err := parseOptionalDecimal(r.CustomCbRate)
		if err != nil || customCb.IsNegative() || customCb.GreaterThan(decimal.NewFromInt(1)) {
			return nil, status.Errorf(codes.InvalidArgument, "rules[%d].custom_cb_rate invalid: %q", rIdx, r.CustomCbRate)
		}
		strategy := int64(r.Strategy)
		if strategy < router.RouteStrategyPriority || strategy > router.RouteStrategyBalanceFirst {
			strategy = router.RouteStrategyPriority
		}
		consec := r.ConsecSwitchCnt
		if consec <= 0 {
			consec = 3
		}
		prio := r.Priority
		if prio <= 0 {
			prio = int64((rIdx + 1) * 10)
		}
		rStatus := int64(r.Status)
		if rStatus != 1 && rStatus != 2 {
			rStatus = 1
		}
		rCode := strings.TrimSpace(r.RuleCode)
		if rCode == "" {
			rCode = fmt.Sprintf("%s_R%d_%d", policyCode, rIdx+1, time.Now().UTC().UnixNano()%100000)
		}
		rName := strings.TrimSpace(r.RuleName)
		if rName == "" {
			rName = fmt.Sprintf("%s · %s", policyName, method)
		}

		seenProd := make(map[int64]struct{}, len(r.Targets))
		targets := make([]model.TRouteRuleTarget, 0, len(r.Targets))
		for tIdx, t := range r.Targets {
			if t.ChannelProductId == 0 {
				return nil, status.Errorf(codes.InvalidArgument, "rules[%d].targets[%d].channel_product_id is required", rIdx, tIdx)
			}
			pid := int64(t.ChannelProductId)
			if _, dup := seenProd[pid]; dup {
				return nil, status.Errorf(codes.InvalidArgument, "duplicate channel_product_id %d in rule %s", pid, method)
			}
			seenProd[pid] = struct{}{}

			accID := int64(t.ChannelAccountId)
			chCode := strings.TrimSpace(t.ChannelCode)
			if l.svcCtx.ProductModel != nil {
				prod, pErr := l.svcCtx.ProductModel.FindOne(l.ctx, pid)
				if pErr != nil {
					if errors.Is(pErr, model.ErrNotFound) {
						return nil, status.Errorf(codes.NotFound, "channel_product_id %d not found", pid)
					}
					return nil, status.Errorf(codes.Internal, "query channel product %d failed: %v", pid, pErr)
				}
				if prod.BizType != int64(in.BizType) {
					return nil, status.Errorf(codes.InvalidArgument, "product %d biz_type mismatch", pid)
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
				sortOrd = int64(tIdx + 1)
			}
			targets = append(targets, model.TRouteRuleTarget{
				ChannelProductId: pid,
				ChannelAccountId: accID,
				ChannelCode:      chCode,
				Weight:           w,
				Sort:             sortOrd,
				Status:           1,
			})
		}
		if len(targets) == 0 {
			return nil, status.Errorf(codes.InvalidArgument, "rules[%d] 至少需要保留 1 个候选上游通道产品", rIdx)
		}
		if err := validateWeightedTargets(strategy, targets, fmt.Sprintf("第 %d 条规则(%s)", rIdx+1, method)); err != nil {
			return nil, err
		}

		prepared = append(prepared, preparedRule{
			rule: model.TRouteRule{
				RuleCode:        rCode,
				RuleName:        rName,
				BizType:         int64(in.BizType),
				TargetType:      1,
				TargetId:        0,
				MethodCode:      method,
				CountryCode:     "",
				Currency:        currency,
				MinAmount:       minAmt,
				MaxAmount:       maxAmt,
				Strategy:        strategy,
				EnableFailover:  boolToInt64(in.AutoFailover),
				CustomCbRate:    customCb,
				ConsecSwitchCnt: consec,
				Priority:        prio,
				Status:          rStatus,
				Remark:          strings.TrimSpace(in.Description),
			},
			targets: targets,
		})
	}

	var (
		existingRow model.TRoutePolicy
		existing    *model.TRoutePolicy
	)
	const qFindPol = "SELECT `id`,`policy_code`,`policy_name`,`biz_type`,`currency`,`is_default`,`check_product_scope`,`skip_open_cb`,`skip_limit_exceeded`," +
		"`skip_off_hours`,`skip_low_balance`,`prefer_drain_payout`,`auto_failover`,`max_failover_retries`,`status`,`description`,`created_at`,`updated_at` " +
		"FROM `t_route_policy` WHERE `policy_code` = ? LIMIT 1"
	findErr := l.svcCtx.DB.QueryRowCtx(l.ctx, &existingRow, qFindPol, policyCode)
	if findErr != nil && !errors.Is(findErr, sqlx.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query route policy %q failed: %v", policyCode, findErr)
	}
	if findErr == nil {
		existing = &existingRow
	}
	if existing != nil && existing.IsDefault == 1 && !in.IsDefault {
		// 允许取消默认仅当存在其他默认，或运营显式通过“设为默认”切换；这里若取消默认导致无默认则保留或允许，但禁止在默认态直接停用
		if st != 1 {
			return nil, status.Error(codes.FailedPrecondition, "默认兜底模板不允许停用，请先切换同币种默认模板")
		}
	}

	var savedID int64
	action := "CREATE_POLICY"
	err := l.svcCtx.DB.TransactCtx(l.ctx, func(txCtx context.Context, session sqlx.Session) error {
		if in.IsDefault {
			if _, err := session.ExecCtx(txCtx, "UPDATE `t_route_policy` SET `is_default` = 0 WHERE `biz_type` = ? AND `currency` = ?", in.BizType, currency); err != nil {
				return err
			}
		}

		if existing == nil {
			const insPol = "INSERT INTO `t_route_policy` (`policy_code`,`policy_name`,`biz_type`,`currency`,`is_default`,`check_product_scope`,`skip_open_cb`,`skip_limit_exceeded`," +
				"`skip_off_hours`,`skip_low_balance`,`prefer_drain_payout`,`auto_failover`,`max_failover_retries`,`status`,`description`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
			res, err := session.ExecCtx(txCtx, insPol,
				policyCode, policyName, in.BizType, currency, boolToInt64(in.IsDefault), boolToInt64(in.CheckProductScope),
				boolToInt64(in.SkipOpenCb), boolToInt64(in.SkipLimitExceeded), boolToInt64(in.SkipOffHours),
				boolToInt64(in.SkipLowBalance), boolToInt64(in.PreferDrainPayout), boolToInt64(in.AutoFailover), retries, st, strings.TrimSpace(in.Description),
			)
			if err != nil {
				return err
			}
			savedID, err = res.LastInsertId()
			if err != nil {
				return err
			}
		} else {
			action = "UPDATE_POLICY"
			savedID = existing.Id
			const updPol = "UPDATE `t_route_policy` SET `policy_name`=?,`biz_type`=?,`currency`=?,`is_default`=?,`check_product_scope`=?,`skip_open_cb`=?,`skip_limit_exceeded`=?," +
				"`skip_off_hours`=?,`skip_low_balance`=?,`prefer_drain_payout`=?,`auto_failover`=?,`max_failover_retries`=?,`status`=?,`description`=? WHERE `id`=?"
			if _, err := session.ExecCtx(txCtx, updPol,
				policyName, in.BizType, currency, boolToInt64(in.IsDefault), boolToInt64(in.CheckProductScope),
				boolToInt64(in.SkipOpenCb), boolToInt64(in.SkipLimitExceeded), boolToInt64(in.SkipOffHours),
				boolToInt64(in.SkipLowBalance), boolToInt64(in.PreferDrainPayout), boolToInt64(in.AutoFailover), retries, st, strings.TrimSpace(in.Description), savedID,
			); err != nil {
				return err
			}
			// 清理旧的子规则与目标，再写入最新全量列表
			if _, err := session.ExecCtx(txCtx,
				"DELETE `t_route_rule_target` FROM `t_route_rule_target` INNER JOIN `t_route_rule` ON `t_route_rule_target`.`rule_id` = `t_route_rule`.`id` WHERE `t_route_rule`.`policy_id` = ?",
				savedID,
			); err != nil {
				return err
			}
			if _, err := session.ExecCtx(txCtx, "DELETE FROM `t_route_rule` WHERE `policy_id` = ?", savedID); err != nil {
				return err
			}
		}

		const insRule = "INSERT INTO `t_route_rule` (`rule_code`,`rule_name`,`policy_id`,`biz_type`,`target_type`,`target_id`,`method_code`,`country_code`,`currency`," +
			"`mcc`,`card_bin_prefix`,`min_amount`,`max_amount`,`strategy`,`enable_failover`,`custom_cb_rate`,`consec_switch_cnt`,`priority`,`status`,`remark`) " +
			"VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
		const insTarget = "INSERT INTO `t_route_rule_target` (`rule_id`,`channel_product_id`,`channel_account_id`,`channel_code`,`weight`,`sort`,`status`) VALUES (?,?,?,?,?,?,?)"

		for i := range prepared {
			r := &prepared[i].rule
			r.PolicyId = savedID
			res, err := session.ExecCtx(txCtx, insRule,
				r.RuleCode, r.RuleName, savedID, r.BizType, r.TargetType, r.TargetId, r.MethodCode, r.CountryCode, r.Currency,
				"", "", r.MinAmount, r.MaxAmount, r.Strategy, r.EnableFailover, r.CustomCbRate, r.ConsecSwitchCnt, r.Priority, r.Status, r.Remark,
			)
			if err != nil {
				return err
			}
			ruleID, err := res.LastInsertId()
			if err != nil {
				return err
			}
			r.Id = ruleID
			for j := range prepared[i].targets {
				t := &prepared[i].targets[j]
				t.RuleId = ruleID
				if _, err := session.ExecCtx(txCtx, insTarget, ruleID, t.ChannelProductId, t.ChannelAccountId, t.ChannelCode, t.Weight, t.Sort, t.Status); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "save route policy %q failed: %v", policyCode, err)
	}

	// 清理 Model 缓存与热更新二级缓存
	if existing != nil && existing.IsDefault == 0 && in.IsDefault && l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateAll(l.ctx, "upsert_route_policy_default:"+policyCode)
	} else if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateRoutePolicies(l.ctx, int64(in.BizType), currency, "upsert_route_policy:"+policyCode)
		if existing != nil && (existing.BizType != int64(in.BizType) || existing.Currency != currency) {
			_ = l.svcCtx.ConfigCache.InvalidateRoutePolicies(l.ctx, existing.BizType, existing.Currency, "upsert_route_policy_old:"+policyCode)
		}
	}

	if l.svcCtx.AuditLogModel != nil {
		snap, _ := json.Marshal(in)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      savedID,
			Action:        action,
			AfterData:     nullString(string(snap)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        policyName,
		})
	}

	loaded, err := l.loadSinglePolicyInfo(policyCode)
	if err != nil {
		return nil, err
	}
	return &pb.UpsertRoutePolicyResp{Policy: loaded}, nil
}

func (l *UpsertRoutePolicyLogic) loadSinglePolicyInfo(policyCode string) (*pb.RoutePolicyInfo, error) {
	listLogic := NewListRoutePoliciesLogic(l.ctx, l.svcCtx)
	resp, err := listLogic.ListRoutePolicies(&pb.ListRoutePoliciesReq{})
	if err != nil {
		return nil, err
	}
	for _, it := range resp.Items {
		if it.PolicyCode == policyCode {
			return it, nil
		}
	}
	return nil, status.Errorf(codes.NotFound, "policy %q not found after save", policyCode)
}

// SetDefaultRoutePolicyLogic 将指定模板设为同业务方向、同币种的默认兜底策略模板。
type SetDefaultRoutePolicyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSetDefaultRoutePolicyLogic 创建切换默认兜底策略模板处理器。
func NewSetDefaultRoutePolicyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SetDefaultRoutePolicyLogic {
	return &SetDefaultRoutePolicyLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}

// SetDefaultRoutePolicy 仅允许将启用中的模板设为默认兜底，并原子取消同方向同币种原默认模板。
func (l *SetDefaultRoutePolicyLogic) SetDefaultRoutePolicy(in *pb.SetDefaultRoutePolicyReq) (*pb.SetDefaultRoutePolicyResp, error) {
	code := strings.TrimSpace(in.PolicyCode)
	if code == "" {
		return nil, status.Error(codes.InvalidArgument, "policy_code is required")
	}
	var target model.TRoutePolicy
	const qFind = "SELECT `id`,`policy_code`,`policy_name`,`biz_type`,`currency`,`is_default`,`check_product_scope`,`skip_open_cb`,`skip_limit_exceeded`," +
		"`skip_off_hours`,`skip_low_balance`,`prefer_drain_payout`,`auto_failover`,`max_failover_retries`,`status`,`description`,`created_at`,`updated_at` " +
		"FROM `t_route_policy` WHERE `policy_code` = ? LIMIT 1"
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &target, qFind, code); err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "policy %q not found", code)
		}
		return nil, status.Errorf(codes.Internal, "query policy %q failed: %v", code, err)
	}
	if target.Status != 1 {
		return nil, status.Error(codes.FailedPrecondition, "仅启用中的策略模板可设为默认兜底")
	}

	err := l.svcCtx.DB.TransactCtx(l.ctx, func(txCtx context.Context, session sqlx.Session) error {
		if _, err := session.ExecCtx(txCtx, "UPDATE `t_route_policy` SET `is_default` = 0 WHERE `biz_type` = ? AND `currency` = ?", target.BizType, target.Currency); err != nil {
			return err
		}
		_, err := session.ExecCtx(txCtx, "UPDATE `t_route_policy` SET `is_default` = 1 WHERE `id` = ?", target.Id)
		return err
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "set default policy %q failed: %v", code, err)
	}

	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateRoutePolicies(l.ctx, target.BizType, target.Currency, "set_default_policy:"+code)
	}
	if l.svcCtx.AuditLogModel != nil {
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      target.Id,
			Action:        "SET_DEFAULT_POLICY",
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        fmt.Sprintf("设为 %s 默认兜底模板: %s", target.Currency, target.PolicyName),
		})
	}

	up := NewUpsertRoutePolicyLogic(l.ctx, l.svcCtx)
	info, err := up.loadSinglePolicyInfo(code)
	if err != nil {
		return nil, err
	}
	return &pb.SetDefaultRoutePolicyResp{Policy: info}, nil
}

// ToggleRoutePolicyStatusLogic 切换路由策略模板的启用/停用状态。
type ToggleRoutePolicyStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewToggleRoutePolicyStatusLogic 创建模板启停处理器。
func NewToggleRoutePolicyStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ToggleRoutePolicyStatusLogic {
	return &ToggleRoutePolicyStatusLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}

// ToggleRoutePolicyStatus 校验默认模板不可停用后更新状态并刷新缓存。
func (l *ToggleRoutePolicyStatusLogic) ToggleRoutePolicyStatus(in *pb.ToggleRoutePolicyStatusReq) (*pb.ToggleRoutePolicyStatusResp, error) {
	code := strings.TrimSpace(in.PolicyCode)
	if code == "" {
		return nil, status.Error(codes.InvalidArgument, "policy_code is required")
	}
	if in.Status != 1 && in.Status != 2 {
		return nil, status.Error(codes.InvalidArgument, "status must be 1 or 2")
	}
	var target model.TRoutePolicy
	const qFind = "SELECT `id`,`policy_code`,`policy_name`,`biz_type`,`currency`,`is_default`,`check_product_scope`,`skip_open_cb`,`skip_limit_exceeded`," +
		"`skip_off_hours`,`skip_low_balance`,`prefer_drain_payout`,`auto_failover`,`max_failover_retries`,`status`,`description`,`created_at`,`updated_at` " +
		"FROM `t_route_policy` WHERE `policy_code` = ? LIMIT 1"
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &target, qFind, code); err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "policy %q not found", code)
		}
		return nil, status.Errorf(codes.Internal, "query policy %q failed: %v", code, err)
	}
	if in.Status == 2 && target.IsDefault == 1 {
		return nil, status.Error(codes.FailedPrecondition, "当前模板为默认兜底模板，请先切换同币种默认模板后再停用")
	}

	if _, err := l.svcCtx.DB.ExecCtx(l.ctx, "UPDATE `t_route_policy` SET `status` = ? WHERE `id` = ?", in.Status, target.Id); err != nil {
		return nil, status.Errorf(codes.Internal, "toggle policy status failed: %v", err)
	}
	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateRoutePolicies(l.ctx, target.BizType, target.Currency, "toggle_policy_status:"+code)
	}
	if l.svcCtx.AuditLogModel != nil {
		action := "ENABLE_POLICY"
		if in.Status == 2 {
			action = "DISABLE_POLICY"
		}
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      target.Id,
			Action:        action,
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        target.PolicyName,
		})
	}
	up := NewUpsertRoutePolicyLogic(l.ctx, l.svcCtx)
	info, err := up.loadSinglePolicyInfo(code)
	if err != nil {
		return nil, err
	}
	return &pb.ToggleRoutePolicyStatusResp{Policy: info}, nil
}

// DeleteRoutePolicyLogic 校验非默认且未被商户组绑定后删除策略模板及子规则。
type DeleteRoutePolicyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeleteRoutePolicyLogic 创建路由策略模板删除处理器。
func NewDeleteRoutePolicyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteRoutePolicyLogic {
	return &DeleteRoutePolicyLogic{ctx: ctx, svcCtx: svcCtx, Logger: logx.WithContext(ctx)}
}

// DeleteRoutePolicy 删除策略模板并级联清理旗下产品路由规则。
func (l *DeleteRoutePolicyLogic) DeleteRoutePolicy(in *pb.DeleteRoutePolicyReq) (*pb.DeleteRoutePolicyResp, error) {
	code := strings.TrimSpace(in.PolicyCode)
	if code == "" {
		return nil, status.Error(codes.InvalidArgument, "policy_code is required")
	}
	var target model.TRoutePolicy
	const qFind = "SELECT `id`,`policy_code`,`policy_name`,`biz_type`,`currency`,`is_default`,`check_product_scope`,`skip_open_cb`,`skip_limit_exceeded`," +
		"`skip_off_hours`,`skip_low_balance`,`prefer_drain_payout`,`auto_failover`,`max_failover_retries`,`status`,`description`,`created_at`,`updated_at` " +
		"FROM `t_route_policy` WHERE `policy_code` = ? LIMIT 1"
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &target, qFind, code); err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return &pb.DeleteRoutePolicyResp{Deleted: false}, nil
		}
		return nil, status.Errorf(codes.Internal, "query policy %q failed: %v", code, err)
	}
	if target.IsDefault == 1 {
		return nil, status.Error(codes.FailedPrecondition, "默认兜底模板不可删除，请先切换其他默认模板")
	}

	var bindCnt int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &bindCnt, "SELECT COUNT(*) FROM `t_route_policy_binding` WHERE `policy_id` = ? AND `status` = 1", target.Id); err != nil {
		return nil, status.Errorf(codes.Internal, "check policy bindings failed: %v", err)
	}
	if bindCnt > 0 {
		return nil, status.Errorf(codes.FailedPrecondition, "该策略模板已被 %d 个商户分组绑定，请先到商户组路由配置解绑后再删", bindCnt)
	}

	err := l.svcCtx.DB.TransactCtx(l.ctx, func(txCtx context.Context, session sqlx.Session) error {
		if _, err := session.ExecCtx(txCtx,
			"DELETE `t_route_rule_target` FROM `t_route_rule_target` INNER JOIN `t_route_rule` ON `t_route_rule_target`.`rule_id` = `t_route_rule`.`id` WHERE `t_route_rule`.`policy_id` = ?",
			target.Id,
		); err != nil {
			return err
		}
		if _, err := session.ExecCtx(txCtx, "DELETE FROM `t_route_rule` WHERE `policy_id` = ?", target.Id); err != nil {
			return err
		}
		_, err := session.ExecCtx(txCtx, "DELETE FROM `t_route_policy` WHERE `id` = ?", target.Id)
		return err
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "delete route policy %q failed: %v", code, err)
	}

	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateRoutePolicies(l.ctx, target.BizType, target.Currency, "delete_policy:"+code)
	}
	if l.svcCtx.AuditLogModel != nil {
		beforeBytes, _ := json.Marshal(target)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      target.Id,
			Action:        "DELETE_POLICY",
			BeforeData:    nullString(string(beforeBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        strings.TrimSpace(in.Reason),
		})
	}
	return &pb.DeleteRoutePolicyResp{Deleted: true}, nil
}

// validateWeightedTargets 校验加权分流策略下单条通道权重范围（1~100）及总和必须等于 100。
func validateWeightedTargets(strategy int64, targets []model.TRouteRuleTarget, label string) error {
	if strategy != router.RouteStrategyWeighted || len(targets) == 0 {
		return nil
	}
	var total int64
	for _, t := range targets {
		if t.Weight < 1 || t.Weight > 100 {
			return status.Errorf(codes.InvalidArgument, "%s 加权分流单条通道权重必须在 1~100 之间", label)
		}
		if t.Status == 1 {
			total += t.Weight
		}
	}
	if total != 100 {
		return status.Errorf(codes.InvalidArgument, "%s 加权分流所有候选通道权重之和必须等于 100（当前为 %d）", label, total)
	}
	return nil
}

func buildRoutePolicyInfo(p *model.TRoutePolicy, rules []*pb.RouteRuleInfo) *pb.RoutePolicyInfo {
	if p == nil {
		return nil
	}
	return &pb.RoutePolicyInfo{
		Id:                 uint64(p.Id),
		PolicyCode:         p.PolicyCode,
		PolicyName:         p.PolicyName,
		BizType:            int32(p.BizType),
		Currency:           p.Currency,
		IsDefault:          p.IsDefault == 1,
		CheckProductScope:  p.CheckProductScope == 1,
		SkipOpenCb:         p.SkipOpenCb == 1,
		SkipLimitExceeded:  p.SkipLimitExceeded == 1,
		SkipOffHours:       p.SkipOffHours == 1,
		SkipLowBalance:     p.SkipLowBalance == 1,
		PreferDrainPayout:  p.PreferDrainPayout == 1,
		AutoFailover:       p.AutoFailover == 1,
		MaxFailoverRetries: int32(p.MaxFailoverRetries),
		Status:             int32(p.Status),
		Description:        p.Description,
		Rules:              rules,
		UpdatedAt:          p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
