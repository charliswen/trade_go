package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// ListRouteRulesLogic 负责按业务类型、生效维度、国家、币种与状态查询全局/分组/商户路由规则及其目标池。
type ListRouteRulesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListRouteRulesLogic 创建路由规则列表查询处理器。
func NewListRouteRulesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListRouteRulesLogic {
	return &ListRouteRulesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListRouteRules 查询 t_route_rule 及关联的 t_route_rule_target 目标通道池。
func (l *ListRouteRulesLogic) ListRouteRules(in *pb.ListRouteRulesReq) (*pb.ListRouteRulesResp, error) {
	where := make([]string, 0, 6)
	args := make([]any, 0, 6)
	if in.BizType > 0 {
		where = append(where, "`biz_type` = ?")
		args = append(args, in.BizType)
	}
	if in.TargetType > 0 {
		where = append(where, "`target_type` = ?")
		args = append(args, in.TargetType)
	}
	if in.TargetId > 0 {
		where = append(where, "`target_id` = ?")
		args = append(args, in.TargetId)
	}
	if c := strings.ToUpper(strings.TrimSpace(in.CountryCode)); c != "" {
		where = append(where, "`country_code` = ?")
		args = append(args, c)
	}
	if cur := strings.ToUpper(strings.TrimSpace(in.Currency)); cur != "" {
		where = append(where, "`currency` = ?")
		args = append(args, cur)
	}
	if in.PolicyId > 0 {
		where = append(where, "`policy_id` = ?")
		args = append(args, in.PolicyId)
	}
	if in.Status > 0 {
		where = append(where, "`status` = ?")
		args = append(args, in.Status)
	}

	q := "SELECT `id`,`rule_code`,`rule_name`,`policy_id`,`biz_type`,`target_type`,`target_id`,`method_code`,`country_code`,`currency`," +
		"`mcc`,`card_bin_prefix`,`min_amount`,`max_amount`,`strategy`,`enable_failover`,`custom_cb_rate`,`consec_switch_cnt`,`priority`,`status`,`remark`,`created_at`,`updated_at` " +
		"FROM `t_route_rule`"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY `priority` ASC, `id` ASC"

	var rules []model.TRouteRule
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rules, q, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query route rules failed: %v", err)
	}

	const qTargets = "SELECT `id`,`rule_id`,`channel_product_id`,`channel_account_id`,`channel_code`,`weight`,`sort`,`status`,`created_at`,`updated_at` " +
		"FROM `t_route_rule_target` WHERE `rule_id` = ? ORDER BY `sort` ASC, `id` ASC"

	items := make([]*pb.RouteRuleInfo, 0, len(rules))
	for i := range rules {
		var targets []model.TRouteRuleTarget
		if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &targets, qTargets, rules[i].Id); err != nil {
			return nil, status.Errorf(codes.Internal, "query targets for rule %s failed: %v", rules[i].RuleCode, err)
		}
		items = append(items, buildRouteRuleInfo(&rules[i], targets))
	}
	return &pb.ListRouteRulesResp{Items: items}, nil
}

func buildRouteRuleInfo(r *model.TRouteRule, targets []model.TRouteRuleTarget) *pb.RouteRuleInfo {
	if r == nil {
		return nil
	}
	pbTargets := make([]*pb.RouteRuleTargetInfo, 0, len(targets))
	for _, t := range targets {
		pbTargets = append(pbTargets, &pb.RouteRuleTargetInfo{
			Id:               uint64(t.Id),
			ChannelProductId: uint64(t.ChannelProductId),
			ChannelAccountId: uint64(t.ChannelAccountId),
			ChannelCode:      t.ChannelCode,
			Weight:           t.Weight,
			Sort:             t.Sort,
			Status:           int32(t.Status),
		})
	}
	return &pb.RouteRuleInfo{
		Id:              uint64(r.Id),
		RuleCode:        r.RuleCode,
		RuleName:        r.RuleName,
		PolicyId:        uint64(r.PolicyId),
		BizType:         int32(r.BizType),
		TargetType:      int32(r.TargetType),
		TargetId:        uint64(r.TargetId),
		MethodCode:      r.MethodCode,
		CountryCode:     r.CountryCode,
		Currency:        r.Currency,
		Mcc:             r.Mcc,
		CardBinPrefix:   r.CardBinPrefix,
		MinAmount:       r.MinAmount.String(),
		MaxAmount:       r.MaxAmount.String(),
		Strategy:        int32(r.Strategy),
		EnableFailover:  r.EnableFailover == 1,
		CustomCbRate:    r.CustomCbRate.String(),
		ConsecSwitchCnt: r.ConsecSwitchCnt,
		Priority:        r.Priority,
		Status:          int32(r.Status),
		Remark:          r.Remark,
		Targets:         pbTargets,
		CreatedAt:       r.CreatedAt.UTC().Format(time.RFC3339),
	}
}
