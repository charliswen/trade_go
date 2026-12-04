package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// ListChannelCostRulesLogic 负责查询通道成本与渠道返佣规则列表。
type ListChannelCostRulesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListChannelCostRulesLogic 创建通道成本规则查询处理器。
func NewListChannelCostRulesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelCostRulesLogic {
	return &ListChannelCostRulesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChannelCostRules 按通道、产品、业务类型、费用场景与状态筛选 t_channel_cost_rule。
func (l *ListChannelCostRulesLogic) ListChannelCostRules(in *pb.ListChannelCostRulesReq) (*pb.ListChannelCostRulesResp, error) {
	where := make([]string, 0, 5)
	args := make([]any, 0, 5)
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		where = append(where, "`channel_code` = ?")
		args = append(args, ch)
	}
	if in.ChannelProductId > 0 {
		where = append(where, "`channel_product_id` = ?")
		args = append(args, in.ChannelProductId)
	}
	if in.BizType > 0 {
		where = append(where, "`biz_type` = ?")
		args = append(args, in.BizType)
	}
	if in.FeeScene > 0 {
		where = append(where, "`fee_scene` = ?")
		args = append(args, in.FeeScene)
	}
	if in.Status > 0 {
		where = append(where, "`status` = ?")
		args = append(args, in.Status)
	}

	q := "SELECT `id`,`rule_code`,`channel_product_id`,`channel_id`,`channel_code`,`channel_account_id`,`biz_type`,`fee_scene`," +
		"`card_scope`,`is_commercial`,`tier_type`,`tier_min_amount`,`tier_max_amount`,`calc_mode`,`rate`,`fixed_fee`,`min_fee`,`max_fee`," +
		"`fee_currency`,`priority`,`effective_at`,`expired_at`,`version`,`status`,`remark`,`created_at`,`updated_at` " +
		"FROM `t_channel_cost_rule`"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY `priority` ASC, `id` ASC"

	var rows []model.TChannelCostRule
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query channel cost rules failed: %v", err)
	}

	items := make([]*pb.ChannelCostRuleInfo, 0, len(rows))
	for i := range rows {
		items = append(items, buildChannelCostRuleInfo(&rows[i]))
	}
	return &pb.ListChannelCostRulesResp{Items: items}, nil
}

func buildChannelCostRuleInfo(r *model.TChannelCostRule) *pb.ChannelCostRuleInfo {
	if r == nil {
		return nil
	}
	info := &pb.ChannelCostRuleInfo{
		Id:               uint64(r.Id),
		RuleCode:         r.RuleCode,
		ChannelProductId: uint64(r.ChannelProductId),
		ChannelId:        uint64(r.ChannelId),
		ChannelCode:      r.ChannelCode,
		ChannelAccountId: uint64(r.ChannelAccountId),
		BizType:          int32(r.BizType),
		FeeScene:         int32(r.FeeScene),
		CardScope:        int32(r.CardScope),
		IsCommercial:     int32(r.IsCommercial),
		TierType:         int32(r.TierType),
		TierMinAmount:    r.TierMinAmount.String(),
		TierMaxAmount:    r.TierMaxAmount.String(),
		CalcMode:         int32(r.CalcMode),
		Rate:             r.Rate.String(),
		FixedFee:         r.FixedFee.String(),
		MinFee:           r.MinFee.String(),
		MaxFee:           r.MaxFee.String(),
		FeeCurrency:      r.FeeCurrency,
		Priority:         r.Priority,
		EffectiveAt:      r.EffectiveAt.UTC().Format(time.RFC3339),
		Version:          r.Version,
		Status:           int32(r.Status),
		Remark:           r.Remark,
		CreatedAt:        r.CreatedAt.UTC().Format(time.RFC3339),
	}
	if r.ExpiredAt.Valid {
		info.ExpiredAt = r.ExpiredAt.Time.UTC().Format(time.RFC3339)
	}
	return info
}
