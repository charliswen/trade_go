package governor

import (
	"errors"
	"strings"

	"github.com/shopspring/decimal"
)

// MaxCircuitSQLInt 是 MySQL 无符号整数阈值列可存储的最大值。
const MaxCircuitSQLInt = 1<<32 - 1

// GlobalCircuitThresholds 表示全局规则的八项原始配置。
type GlobalCircuitThresholds struct {
	WindowMinutes      int64
	MinSamples         int64
	MinSuccessRate     string
	MaxConsecFailures  int64
	TimeoutThresholdMs int64
	CooldownSeconds    int64
	HalfOpenProbes     int64
	RecoverRate        string
}

// ApplyTo 将全局阈值转换为熔断规则，拒绝超出存储精度或取值范围的配置。
func (cfg GlobalCircuitThresholds) ApplyTo(spec CircuitRuleSpec) (CircuitRuleSpec, error) {
	if cfg.WindowMinutes <= 0 || cfg.WindowMinutes > MaxCircuitSQLInt/60 ||
		cfg.MinSamples <= 0 || cfg.MinSamples > MaxCircuitSQLInt ||
		cfg.MaxConsecFailures < 0 || cfg.MaxConsecFailures > MaxCircuitSQLInt ||
		cfg.TimeoutThresholdMs < 0 || cfg.TimeoutThresholdMs > MaxCircuitSQLInt ||
		cfg.CooldownSeconds <= 0 || cfg.CooldownSeconds > MaxCircuitSQLInt ||
		cfg.HalfOpenProbes <= 0 || cfg.HalfOpenProbes > MaxCircuitSQLInt {
		return spec, errors.New("invalid global circuit threshold")
	}
	spec.WindowSeconds, spec.MinRequests = cfg.WindowMinutes*60, cfg.MinSamples
	spec.MaxConsecFails, spec.TimeoutThresholdMs = cfg.MaxConsecFailures, cfg.TimeoutThresholdMs
	spec.CooldownSeconds, spec.HalfOpenProbes = cfg.CooldownSeconds, cfg.HalfOpenProbes
	var err error
	spec.MinSuccessRate, err = ParseCircuitRate(cfg.MinSuccessRate)
	if err != nil {
		return spec, errors.New("min_success_rate must be a decimal with up to 8 fractional digits")
	}
	spec.RecoverRate, err = ParseCircuitRate(cfg.RecoverRate)
	if err != nil {
		return spec, errors.New("recover_rate must be a decimal with up to 8 fractional digits")
	}
	if err := ValidateCircuitRuleSpec(spec); err != nil {
		return spec, err
	}
	return spec, nil
}

// ParseCircuitRate 解析可无损存入八位小数列的定点费率。
func ParseCircuitRate(raw string) (decimal.Decimal, error) {
	value := strings.TrimSpace(raw)
	// 仅接收固定小数，避免外部输入构造极端指数或超出数据库精度。
	if len(value) > 20 || strings.ContainsAny(value, "eE") {
		return decimal.Zero, errors.New("rate must use fixed-point decimal notation")
	}
	rate, err := decimal.NewFromString(value)
	if err != nil {
		return decimal.Zero, err
	}
	if !rate.Equal(rate.Truncate(8)) {
		return decimal.Zero, errors.New("rate must have at most 8 fractional digits")
	}
	return rate, nil
}
