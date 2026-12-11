package logic

import (
	"context"
	"errors"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/governor"
	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

const (
	globalCircuitRuleCode = "CB_GLOBAL_DEFAULT"
	globalCircuitRuleName = "全局默认熔断器"
)

func defaultGlobalCircuitSpec() governor.CircuitRuleSpec {
	return governor.CircuitRuleSpec{
		RuleCode: globalCircuitRuleCode, RuleName: globalCircuitRuleName,
		WindowSeconds: 300, MinRequests: 20, MinSuccessRate: decimal.RequireFromString("0.75"),
		MaxConsecFails: 8, TimeoutThresholdMs: 8000, CooldownSeconds: 180,
		HalfOpenProbes: 5, RecoverRate: decimal.RequireFromString("0.80"), AutoRecover: true,
		NotifyEnabled: true, TriggerMode: governor.CircuitTriggerAny, ActionType: governor.CircuitActionOpen,
	}
}

func globalCircuitConfig(spec governor.CircuitRuleSpec, updatedAt time.Time) *pb.GlobalCircuitConfig {
	rate := spec.RecoverRate.String()
	if updatedAt.IsZero() && spec.RuleCode == globalCircuitRuleCode {
		rate = spec.RecoverRate.StringFixed(2)
	}
	return &pb.GlobalCircuitConfig{
		WindowMinutes: spec.WindowSeconds / 60, MinSamples: spec.MinRequests,
		MinSuccessRate: spec.MinSuccessRate.String(), MaxConsecFailures: spec.MaxConsecFails,
		TimeoutThresholdMs: spec.TimeoutThresholdMs, CooldownSeconds: spec.CooldownSeconds,
		HalfOpenProbes: spec.HalfOpenProbes, RecoverRate: rate, UpdatedAt: circuitTimestamp(updatedAt),
	}
}

func circuitTimestamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func loadGlobalCircuitConfig(ctx context.Context, db sqlx.Session) (*pb.GlobalCircuitConfig, int64, error) {
	const q = "SELECT id, window_seconds, min_requests, min_success_rate, max_consec_fails, timeout_threshold_ms, " +
		"cooldown_seconds, half_open_probes, recover_rate, updated_at FROM t_channel_circuit_rule WHERE rule_code = ?"
	var row model.TChannelCircuitRule
	if err := db.QueryRowPartialCtx(ctx, &row, q, globalCircuitRuleCode); err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return globalCircuitConfig(defaultGlobalCircuitSpec(), time.Time{}), 0, nil
		}
		return nil, 0, err
	}
	spec := convertCircuitRuleSpecs([]model.TChannelCircuitRule{row})[0]
	return globalCircuitConfig(spec, row.UpdatedAt), row.Id, nil
}

func validateGlobalCircuitConfig(cfg *pb.GlobalCircuitConfig) (governor.CircuitRuleSpec, error) {
	spec := defaultGlobalCircuitSpec()
	if cfg == nil {
		return spec, status.Error(codes.InvalidArgument, "config is required")
	}
	thresholds := governor.GlobalCircuitThresholds{
		WindowMinutes: cfg.WindowMinutes, MinSamples: cfg.MinSamples, MinSuccessRate: cfg.MinSuccessRate,
		MaxConsecFailures: cfg.MaxConsecFailures, TimeoutThresholdMs: cfg.TimeoutThresholdMs,
		CooldownSeconds: cfg.CooldownSeconds, HalfOpenProbes: cfg.HalfOpenProbes, RecoverRate: cfg.RecoverRate,
	}
	validated, err := thresholds.ApplyTo(spec)
	if err != nil {
		return spec, status.Error(codes.InvalidArgument, err.Error())
	}
	return validated, nil
}

func loadCircuitSpecs(ctx context.Context, cache *svc.ChannelConfigCache, bizType int64) ([]governor.CircuitRuleSpec, error) {
	rows, err := cache.GetCircuitRules(ctx, bizType)
	if err != nil {
		return nil, err
	}
	// 已保存的固定编码优先于同等作用域的历史通用规则。
	rules := convertCircuitRuleSpecs(rows)
	for i := range rules {
		if rules[i].RuleCode == globalCircuitRuleCode && rules[i].BizType == 0 {
			rules[0], rules[i] = rules[i], rules[0]
			return rules, nil
		}
	}
	return append(rules, defaultGlobalCircuitSpec()), nil
}
