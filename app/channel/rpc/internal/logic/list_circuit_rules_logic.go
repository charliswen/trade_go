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

// ListCircuitRulesLogic 负责按业务类型、通道编码与启用状态查询通道自动熔断规则列表。
type ListCircuitRulesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListCircuitRulesLogic 创建熔断规则列表查询处理器。
func NewListCircuitRulesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCircuitRulesLogic {
	return &ListCircuitRulesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListCircuitRules 查询 t_channel_circuit_rule 熔断规则清单。
func (l *ListCircuitRulesLogic) ListCircuitRules(in *pb.ListCircuitRulesReq) (*pb.ListCircuitRulesResp, error) {
	where := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if in.BizType > 0 {
		where = append(where, "`biz_type` = ?")
		args = append(args, in.BizType)
	}
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		where = append(where, "`channel_code` = ?")
		args = append(args, ch)
	}
	if in.Status > 0 {
		where = append(where, "`status` = ?")
		args = append(args, in.Status)
	}

	q := "SELECT `id`,`rule_code`,`rule_name`,`biz_type`,`channel_code`,`channel_account_id`,`window_seconds`,`min_requests`," +
		"`min_success_rate`,`max_consec_fails`,`max_avg_latency_ms`,`timeout_threshold_ms`,`recover_rate`,`trigger_mode`,`action_type`,`degrade_weight`,`cooldown_seconds`," +
		"`half_open_probes`,`auto_recover`,`notify_enabled`,`status`,`remark`,`created_at`,`updated_at` FROM `t_channel_circuit_rule`"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY `id` ASC"

	var rows []model.TChannelCircuitRule
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query circuit rules failed: %v", err)
	}

	items := make([]*pb.CircuitRuleInfo, 0, len(rows))
	for i := range rows {
		items = append(items, buildCircuitRuleInfo(&rows[i]))
	}
	return &pb.ListCircuitRulesResp{Items: items}, nil
}

func buildCircuitRuleInfo(r *model.TChannelCircuitRule) *pb.CircuitRuleInfo {
	if r == nil {
		return nil
	}
	return &pb.CircuitRuleInfo{
		Id:                 uint64(r.Id),
		RuleCode:           r.RuleCode,
		RuleName:           r.RuleName,
		BizType:            int32(r.BizType),
		ChannelCode:        r.ChannelCode,
		ChannelAccountId:   uint64(r.ChannelAccountId),
		WindowSeconds:      r.WindowSeconds,
		MinRequests:        r.MinRequests,
		MinSuccessRate:     r.MinSuccessRate.String(),
		MaxConsecFails:     r.MaxConsecFails,
		MaxAvgLatencyMs:    r.MaxAvgLatencyMs,
		TimeoutThresholdMs: r.TimeoutThresholdMs,
		RecoverRate:        r.RecoverRate.String(),
		TriggerMode:        int32(r.TriggerMode),
		ActionType:         int32(r.ActionType),
		DegradeWeight:      r.DegradeWeight,
		CooldownSeconds:    r.CooldownSeconds,
		HalfOpenProbes:     r.HalfOpenProbes,
		AutoRecover:        r.AutoRecover == 1,
		NotifyEnabled:      r.NotifyEnabled == 1,
		Status:             int32(r.Status),
		Remark:             r.Remark,
		CreatedAt:          r.CreatedAt.UTC().Format(time.RFC3339),
	}
}
