// Package money 封装基于 shopspring/decimal 的金融级精算工具，全链路严禁使用 float32/float64。
package money

import (
	"fmt"

	"github.com/shopspring/decimal"
)

const (
	// DBAmountScale 对应全库金额字段 DECIMAL(20,6) 的小数精度。
	DBAmountScale int32 = 6
	// DBRateScale 对应全库汇率与比例费率字段 DECIMAL(18,8) 的小数精度。
	DBRateScale int32 = 8
)

// Parse 从十进制字符串严格解析金额或费率（严禁从 float64 构造）。
func Parse(s string) (decimal.Decimal, error) {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero, fmt.Errorf("money: invalid decimal %q: %w", s, err)
	}
	return d, nil
}

// RoundAmount 按四舍五入保留 6 位小数，对齐数据库 DECIMAL(20,6)。
func RoundAmount(d decimal.Decimal) decimal.Decimal {
	return d.Round(DBAmountScale)
}

// ToMinorUnits 按币种最小单位指数将主单位金额转换为上游 PSP 所需的整数最小单位
// （如 USD minorUnit=2 时 12.34 -> 1234；JPY minorUnit=0；KWD minorUnit=3）。
func ToMinorUnits(amount decimal.Decimal, minorUnit int32) (int64, error) {
	if minorUnit < 0 || minorUnit > 6 {
		return 0, fmt.Errorf("money: unsupported minor_unit %d", minorUnit)
	}
	scaled := amount.Shift(minorUnit)
	if !scaled.IsInteger() {
		return 0, fmt.Errorf("money: amount %s has excess precision for minor_unit %d", amount.String(), minorUnit)
	}
	if !scaled.BigInt().IsInt64() {
		return 0, fmt.Errorf("money: minor unit overflow for %s", amount.String())
	}
	return scaled.IntPart(), nil
}

// FromMinorUnits 将上游 PSP 返回的整数最小单位还原为主单位 decimal。
func FromMinorUnits(minor int64, minorUnit int32) (decimal.Decimal, error) {
	if minorUnit < 0 || minorUnit > 6 {
		return decimal.Zero, fmt.Errorf("money: unsupported minor_unit %d", minorUnit)
	}
	return decimal.New(minor, -minorUnit), nil
}

// CalcFinalProfit 按全平台统一利润口径计算最终毛利：
// final_profit = 商户收费(merchantIncome) - 通道成本(channelCost) - 代理分润(agentComm) + 上游返利(channelRebate)。
func CalcFinalProfit(merchantIncome, channelCost, agentComm, channelRebate decimal.Decimal) decimal.Decimal {
	return RoundAmount(merchantIncome.Sub(channelCost).Sub(agentComm).Add(channelRebate))
}

// CalcRollingReserve 计算本次交易应计提的滚动保证金金额（支持滚保上限 capAmount；capAmount <= 0 表示不设上限）。
func CalcRollingReserve(txAmount, rate, currentReserve, capAmount decimal.Decimal) decimal.Decimal {
	if txAmount.LessThanOrEqual(decimal.Zero) || rate.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero
	}
	target := RoundAmount(txAmount.Mul(rate))
	if capAmount.LessThanOrEqual(decimal.Zero) {
		return target
	}
	// 受滚动上限约束时，本次计提不超过剩余可用空间 (capAmount - currentReserve)
	room := capAmount.Sub(currentReserve)
	if room.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero
	}
	if target.GreaterThan(room) {
		return RoundAmount(room)
	}
	return target
}

// InverseRate 计算正向汇率的精确倒数（保留 DBRateScale=8 位小数，与 DECIMAL(18,8) 字段精度一致）。
func InverseRate(directRate decimal.Decimal) (decimal.Decimal, error) {
	if directRate.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero, fmt.Errorf("money: fx rate must be positive, got %s", directRate)
	}
	return decimal.NewFromInt(1).DivRound(directRate, DBRateScale), nil
}

// CrossRateViaPivot 通过锚定币种（如 USD）计算 base->quote 交叉汇率：
// 若 1 pivot = basePerPivot base 且 1 pivot = quotePerPivot quote，则 1 base = (quotePerPivot / basePerPivot) quote。
func CrossRateViaPivot(basePerPivot, quotePerPivot decimal.Decimal) (decimal.Decimal, error) {
	if basePerPivot.LessThanOrEqual(decimal.Zero) || quotePerPivot.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero, fmt.Errorf("money: pivot rates must be positive")
	}
	return quotePerPivot.DivRound(basePerPivot, DBRateScale), nil
}
