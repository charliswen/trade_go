package logic

import (
	"context"
	"encoding/json"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// SaveGlobalCircuitConfigLogic 保存全局默认阈值并广播热更新。
type SaveGlobalCircuitConfigLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSaveGlobalCircuitConfigLogic 创建全局熔断配置处理器。
func NewSaveGlobalCircuitConfigLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SaveGlobalCircuitConfigLogic {
	return &SaveGlobalCircuitConfigLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SaveGlobalCircuitConfig 保存全局默认阈值并广播热更新。
func (l *SaveGlobalCircuitConfigLogic) SaveGlobalCircuitConfig(in *pb.SaveGlobalCircuitConfigReq) (*pb.SaveGlobalCircuitConfigResp, error) {
	spec, err := validateGlobalCircuitConfig(in.GetConfig())
	if err != nil {
		return nil, err
	}
	// 阈值和审计日志同事务提交，避免并发初始化产生重复默认规则。
	const save = "INSERT INTO t_channel_circuit_rule (rule_code, rule_name, biz_type, channel_code, channel_account_id, " +
		"window_seconds, min_requests, min_success_rate, max_consec_fails, max_avg_latency_ms, timeout_threshold_ms, " +
		"cooldown_seconds, half_open_probes, recover_rate, status, action_type, trigger_mode, auto_recover, notify_enabled) " +
		"VALUES (?, ?, 0, '', 0, ?, ?, ?, ?, 0, ?, ?, ?, ?, 1, 1, 1, 1, 1) " +
		"ON DUPLICATE KEY UPDATE rule_name = ?, biz_type = 0, channel_code = '', channel_account_id = 0, " +
		"window_seconds = ?, min_requests = ?, min_success_rate = ?, max_consec_fails = ?, max_avg_latency_ms = 0, " +
		"timeout_threshold_ms = ?, cooldown_seconds = ?, half_open_probes = ?, recover_rate = ?, " +
		"status = 1, action_type = 1, trigger_mode = 1, auto_recover = 1, notify_enabled = 1, updated_at = CURRENT_TIMESTAMP"
	values := []any{spec.RuleName, spec.WindowSeconds, spec.MinRequests, spec.MinSuccessRate, spec.MaxConsecFails,
		spec.TimeoutThresholdMs, spec.CooldownSeconds, spec.HalfOpenProbes, spec.RecoverRate}
	args := append(append([]any{spec.RuleCode}, values...), values...)
	var config *pb.GlobalCircuitConfig
	err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, tx sqlx.Session) error {
		if _, err := tx.ExecCtx(ctx, save, args...); err != nil {
			return err
		}
		updated, id, err := loadGlobalCircuitConfig(ctx, tx)
		if err != nil {
			return err
		}
		config = updated
		after, err := json.Marshal(config)
		if err != nil {
			return err
		}
		_, err = tx.ExecCtx(ctx, "INSERT INTO t_channel_audit_log "+
			"(target_type, target_id, action, after_data, trigger_source, operator_id, reason) VALUES (5, ?, 'UPDATE', ?, 2, ?, ?)",
			id, string(after), in.OperatorId, "更新全局默认熔断阈值")
		return err
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "save global circuit config: %v", err)
	}
	if l.svcCtx.ConfigCache != nil {
		if err := l.svcCtx.ConfigCache.InvalidateCircuitRules(l.ctx, "save_global_circuit_config"); err != nil {
			l.Errorf("broadcast global circuit config change: %v", err)
		}
	}
	return &pb.SaveGlobalCircuitConfigResp{Config: config}, nil
}
