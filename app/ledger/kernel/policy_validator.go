package kernel

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/pkg/money"
)

var hhmmPattern = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// AccountPolicyInput 封装待校验和规范化的账户结算、保证金、预支及提现费策略原始入参。
type AccountPolicyInput struct {
	SettleCycleType       int32
	SettleDays            uint32
	SettleTime            string
	SettleTimezone        string
	RollingReserveEnabled bool
	RollingReserveRate    string
	RollingReserveDays    uint32
	RollingReserveCap     string
	FixedReserveTarget    string
	FixedReserveAutoFill  bool
	AdvanceEnabled        bool
	AdvanceLimit          string
	AdvanceAutoRepay      bool
	WarnBalance           string
	WithdrawFeeType       int32
	WithdrawFeeRate       string
	WithdrawFeeFixed      string
	WithdrawFxMarkup      string
}

// AccountPolicyNormalized 表示经过严格校验和精度规范化后的策略值（可直接落库）。
type AccountPolicyNormalized struct {
	SettleCycleType       int64
	SettleDays            int64
	SettleTime            string
	SettleTimezone        string
	RollingReserveEnabled int64
	RollingReserveRate    decimal.Decimal
	RollingReserveDays    int64
	RollingReserveCap     decimal.Decimal
	FixedReserveTarget    decimal.Decimal
	FixedReserveAutoFill  int64
	AdvanceEnabled        int64
	AdvanceLimit          decimal.Decimal
	AdvanceAutoRepay      int64
	WarnBalance           decimal.Decimal
	WithdrawFeeType       int64
	WithdrawFeeRate       decimal.Decimal
	WithdrawFeeFixed      decimal.Decimal
	WithdrawFxMarkup      decimal.Decimal
}

// ValidateAccountStatus 校验资金账户状态是否属于合法枚举值（1:正常; 2:只进不出; 3:全冻结; 4:已销户）。
func ValidateAccountStatus(status int32) error {
	if status < int32(AccountStatusNormal) || status > int32(AccountStatusClosed) {
		return fmt.Errorf("invalid account status %d: must be in [1, 4]", status)
	}
	return nil
}

// ValidateAndNormalizeAccountPolicy 对账户结算周期、时区、滚保/定额保、预支限额与提现手续费进行全量合法性校验。
func ValidateAndNormalizeAccountPolicy(in AccountPolicyInput) (*AccountPolicyNormalized, error) {
	cycleType := int64(in.SettleCycleType)
	if cycleType != SettleCycleDN && cycleType != SettleCycleTN && cycleType != SettleCycleReal {
		return nil, fmt.Errorf("invalid settle_cycle_type %d: must be 1(D+N), 2(T+N), or 3(T+0)", in.SettleCycleType)
	}
	settleDays := int64(in.SettleDays)
	if cycleType == SettleCycleReal {
		// 实时 T+0 强制归零结算天数，防止出现“T+0 且 settle_days>0”的二义性配置
		settleDays = 0
	} else if settleDays > 365 {
		return nil, fmt.Errorf("settle_days %d exceeds maximum 365", settleDays)
	}

	settleTime := strings.TrimSpace(in.SettleTime)
	if settleTime == "" {
		settleTime = "00:00"
	}
	if !hhmmPattern.MatchString(settleTime) {
		return nil, fmt.Errorf("invalid settle_time %q: expected HH:mm", settleTime)
	}

	settleTZ := strings.TrimSpace(in.SettleTimezone)
	if settleTZ == "" {
		settleTZ = "UTC"
	}
	if _, err := time.LoadLocation(settleTZ); err != nil {
		return nil, fmt.Errorf("invalid settle_timezone %q: %w", settleTZ, err)
	}

	rollingRate, err := parseNonNegRate(in.RollingReserveRate, "rolling_reserve_rate")
	if err != nil {
		return nil, err
	}
	rollingDays := int64(in.RollingReserveDays)
	if in.RollingReserveEnabled {
		if !rollingRate.IsPositive() {
			return nil, fmt.Errorf("rolling_reserve_rate must be > 0 when rolling reserve is enabled")
		}
		if rollingDays <= 0 {
			rollingDays = 90
		}
		if rollingDays > 3650 {
			return nil, fmt.Errorf("rolling_reserve_days %d exceeds maximum 3650", rollingDays)
		}
	} else if rollingDays <= 0 {
		rollingDays = 90
	}

	rollingCap, err := parseNonNegAmount(in.RollingReserveCap, "rolling_reserve_cap")
	if err != nil {
		return nil, err
	}
	fixedTarget, err := parseNonNegAmount(in.FixedReserveTarget, "fixed_reserve_target")
	if err != nil {
		return nil, err
	}
	advanceLimit, err := parseNonNegAmount(in.AdvanceLimit, "advance_limit")
	if err != nil {
		return nil, err
	}
	warnBalance, err := parseNonNegAmount(in.WarnBalance, "warn_balance")
	if err != nil {
		return nil, err
	}

	withdrawFeeType := int64(in.WithdrawFeeType)
	if withdrawFeeType == 0 {
		withdrawFeeType = WithdrawFeeFixed
	}
	if withdrawFeeType < WithdrawFeeFixed || withdrawFeeType > WithdrawFeeRateFixed {
		return nil, fmt.Errorf("invalid withdraw_fee_type %d: must be 1, 2, or 3", in.WithdrawFeeType)
	}
	withdrawFeeRate, err := parseNonNegRate(in.WithdrawFeeRate, "withdraw_fee_rate")
	if err != nil {
		return nil, err
	}
	withdrawFeeFixed, err := parseNonNegAmount(in.WithdrawFeeFixed, "withdraw_fee_fixed")
	if err != nil {
		return nil, err
	}
	withdrawFxMarkup, err := parseNonNegRate(in.WithdrawFxMarkup, "withdraw_fx_markup")
	if err != nil {
		return nil, err
	}

	var rollingEnabled, fixedAutoFill, advanceEnabled, advanceAutoRepay int64
	if in.RollingReserveEnabled {
		rollingEnabled = 1
	}
	if in.FixedReserveAutoFill {
		fixedAutoFill = 1
	}
	if in.AdvanceEnabled {
		advanceEnabled = 1
	}
	if in.AdvanceAutoRepay {
		advanceAutoRepay = 1
	}

	return &AccountPolicyNormalized{
		SettleCycleType:       cycleType,
		SettleDays:            settleDays,
		SettleTime:            settleTime,
		SettleTimezone:        settleTZ,
		RollingReserveEnabled: rollingEnabled,
		RollingReserveRate:    rollingRate,
		RollingReserveDays:    rollingDays,
		RollingReserveCap:     rollingCap,
		FixedReserveTarget:    fixedTarget,
		FixedReserveAutoFill:  fixedAutoFill,
		AdvanceEnabled:        advanceEnabled,
		AdvanceLimit:          advanceLimit,
		AdvanceAutoRepay:      advanceAutoRepay,
		WarnBalance:           warnBalance,
		WithdrawFeeType:       withdrawFeeType,
		WithdrawFeeRate:       withdrawFeeRate,
		WithdrawFeeFixed:      withdrawFeeFixed,
		WithdrawFxMarkup:      withdrawFxMarkup,
	}, nil
}

func parseNonNegAmount(raw, field string) (decimal.Decimal, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return decimal.Zero.Round(money.DBAmountScale), nil
	}
	d, err := money.Parse(s)
	if err != nil {
		return decimal.Zero, fmt.Errorf("invalid %s %q: %w", field, raw, err)
	}
	if d.IsNegative() {
		return decimal.Zero, fmt.Errorf("%s must be non-negative", field)
	}
	return money.RoundAmount(d), nil
}

func parseNonNegRate(raw, field string) (decimal.Decimal, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return decimal.Zero.Round(money.DBRateScale), nil
	}
	d, err := money.Parse(s)
	if err != nil {
		return decimal.Zero, fmt.Errorf("invalid %s %q: %w", field, raw, err)
	}
	if d.IsNegative() || d.GreaterThanOrEqual(decimal.NewFromInt(1)) {
		return decimal.Zero, fmt.Errorf("%s must be in [0, 1)", field)
	}
	return d.Round(money.DBRateScale), nil
}
