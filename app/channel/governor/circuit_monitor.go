package governor

import (
	"context"
	"strings"

	"github.com/shopspring/decimal"
)

// CircuitMonitorProduct 描述参与四维监控聚合的产品及其账号信息。
type CircuitMonitorProduct struct {
	BizType       int32           `db:"biz_type"`
	ChannelCode   string          `db:"channel_code"`
	ChannelName   string          `db:"channel_name"`
	AdapterCode   string          `db:"adapter_code"`
	AccountID     int64           `db:"account_id"`
	AccountCode   string          `db:"account_code"`
	AccountName   string          `db:"account_name"`
	Mid           string          `db:"mid"`
	AccountStatus int32           `db:"account_status"`
	MethodCode    string          `db:"method_code"`
	Currency      string          `db:"currency"`
	ProductID     int64           `db:"product_id"`
	ProductLimit  decimal.Decimal `db:"product_limit"`
	AccountLimit  decimal.Decimal `db:"account_limit"`
	LimitTimezone string          `db:"limit_timezone"`
}

type circuitMonitorKey struct {
	bizType          int32
	accountID        int64
	method, currency string
}

// CircuitMonitorGroup 汇总同一方向、账号、方式及币种下的产品档位。
type CircuitMonitorGroup struct {
	CircuitMonitorProduct
	products []CircuitMonitorProduct
}

// GroupCircuitProducts 规范化维度并按首个产品的出现顺序返回聚合分组。
func GroupCircuitProducts(rows []CircuitMonitorProduct) []CircuitMonitorGroup {
	groups := make([]CircuitMonitorGroup, 0)
	index := make(map[circuitMonitorKey]int)
	for _, p := range rows {
		p.ChannelCode = normalizeCircuitDimension(p.ChannelCode)
		p.MethodCode, p.Currency = normalizeCircuitDimension(p.MethodCode), normalizeCircuitDimension(p.Currency)
		key := circuitMonitorKey{p.BizType, p.AccountID, p.MethodCode, p.Currency}
		i, ok := index[key]
		if !ok {
			i = len(groups)
			index[key] = i
			groups = append(groups, CircuitMonitorGroup{CircuitMonitorProduct: p})
		}
		groups[i].products = append(groups[i].products, p)
	}
	return groups
}

// Matches 判断关键词是否命中监控行的显示字段。
func (g CircuitMonitorGroup) Matches(keyword string) bool {
	keyword = normalizeCircuitDimension(keyword)
	if keyword == "" {
		return true
	}
	for _, label := range []string{g.ChannelCode, g.ChannelName, g.AdapterCode, g.AccountCode, g.AccountName, g.Mid, g.MethodCode, g.Currency} {
		if strings.Contains(normalizeCircuitDimension(label), keyword) {
			return true
		}
	}
	return false
}

// DailyUsage 优先汇总设限产品的日使用率，无设限产品时回退账号。
func (g CircuitMonitorGroup) DailyUsage(ctx context.Context, tracker *QuotaTracker) (string, bool, error) {
	limit, used := decimal.Zero, decimal.Zero
	for _, p := range g.products {
		if !p.ProductLimit.IsPositive() {
			continue
		}
		value, err := tracker.GetDailyUsed(ctx, QuotaScopeProduct, p.ProductID, g.LimitTimezone)
		if err != nil {
			return "", true, err
		}
		limit, used = limit.Add(p.ProductLimit), used.Add(value)
	}
	if !limit.IsPositive() && g.AccountLimit.IsPositive() {
		var err error
		limit = g.AccountLimit
		used, err = tracker.GetDailyUsed(ctx, QuotaScopeAccount, g.AccountID, g.LimitTimezone)
		if err != nil {
			return "", true, err
		}
	}
	if !limit.IsPositive() {
		return "-1", false, nil
	}
	return used.Shift(2).DivRound(limit, 8).String(), true, nil
}

// ProductCount 返回该分组内的产品档位数。
func (g CircuitMonitorGroup) ProductCount() int64 { return int64(len(g.products)) }
