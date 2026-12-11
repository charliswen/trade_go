package channel_test

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"trade_go/app/channel/governor"
	"trade_go/app/channel/router"
)

// TestCircuitMonitorGroupsProductTiers 验证金额档位合并、产品限额优先和账号限额兜底。
func TestCircuitMonitorGroupsProductTiers(t *testing.T) {
	ctx := context.Background()
	quota := governor.NewQuotaTracker(nil, nil)
	for _, used := range []struct {
		scope  string
		id     int64
		amount int64
	}{{governor.QuotaScopeProduct, 1, 100}, {governor.QuotaScopeProduct, 2, 150}, {governor.QuotaScopeAccount, 10, 300}} {
		if err := quota.RecordUsage(ctx, used.scope, used.id, "UTC", decimal.NewFromInt(used.amount)); err != nil {
			t.Fatal(err)
		}
	}
	first := governor.CircuitMonitorProduct{BizType: 1, AccountID: 10, ChannelCode: "CH", MethodCode: " card ", Currency: "usd",
		ProductID: 1, ProductLimit: decimal.NewFromInt(100), AccountLimit: decimal.NewFromInt(1000), LimitTimezone: "UTC"}
	second, third := first, first
	second.MethodCode, second.ProductID, second.ProductLimit = "CARD", 2, decimal.NewFromInt(300)
	third.MethodCode, third.ProductID, third.ProductLimit = "BANK", 3, decimal.Zero
	groups := governor.GroupCircuitProducts([]governor.CircuitMonitorProduct{first, second, third})
	if len(groups) != 2 || groups[0].ProductCount() != 2 || groups[1].ProductCount() != 1 {
		t.Fatalf("expected two method buckets: %+v", groups)
	}
	for i, want := range []string{"62.5", "30"} {
		pct, limited, err := groups[i].DailyUsage(ctx, quota)
		if err != nil || !limited || pct != want {
			t.Fatalf("bucket %d expected %s, got %s (%v, %v)", i, want, pct, limited, err)
		}
	}
}

// TestCircuitRouteAdmitsOneProductTier 验证半开时同一请求只返回一个同维度档位，未入选档位不占配额。
func TestCircuitRouteAdmitsOneProductTier(t *testing.T) {
	cb := governor.NewCircuitBreaker(nil)
	for _, method := range []string{"CARD", "BANK"} {
		cb.SetState(1, "CH", 9, method, "USD", governor.CircuitHalfOpen, 180, 1, decimal.Zero, "人工半开")
	}
	pool := []router.ProductCandidate{
		{ProductID: 1, AccountID: 9, ChannelCode: "CH", MethodCode: "CARD", Currency: "USD"},
		{ProductID: 2, AccountID: 9, ChannelCode: "CH", MethodCode: "CARD", Currency: "USD"},
		{ProductID: 3, AccountID: 9, ChannelCode: "CH", MethodCode: "BANK", Currency: "USD"},
	}
	candidates := router.AdmitCircuitCandidates(cb, 1, pool, []router.SelectedCandidate{{ProductID: 1}, {ProductID: 2}}, nil)
	if len(candidates) != 1 || candidates[0].ProductID != 1 {
		t.Fatalf("expected one shared half-open probe, got %+v", candidates)
	}
	if d := cb.Evaluate(1, "CH", 9, "BANK", "USD"); d.Blocked {
		t.Fatalf("unselected method consumed probe: %+v", d)
	}
	if d := cb.Evaluate(1, "CH", 9, "CARD", "USD"); !d.Blocked {
		t.Fatalf("selected method did not consume probe: %+v", d)
	}
}

// TestGlobalCircuitConfigValidation 验证全局配置拒绝越界值和数据库无法精确保存的恢复率。
func TestGlobalCircuitConfigValidation(t *testing.T) {
	rule := governor.CircuitRuleSpec{TriggerMode: governor.CircuitTriggerAny, ActionType: governor.CircuitActionOpen}
	for _, tc := range []struct {
		seconds int64
		rate    string
		valid   bool
	}{{180, "0.80", true}, {180, "1.01", false}, {180, "0.800000001", false}, {governor.MaxCircuitSQLInt + 1, "0.80", false}} {
		c := governor.GlobalCircuitThresholds{WindowMinutes: 5, MinSamples: 20, MinSuccessRate: "0.75",
			MaxConsecFailures: 8, TimeoutThresholdMs: 8000, CooldownSeconds: tc.seconds, HalfOpenProbes: 5, RecoverRate: tc.rate}
		r, err := c.ApplyTo(rule)
		if (err == nil) != tc.valid {
			t.Fatalf("validate %v: %v", c, err)
		}
		if tc.valid && (r.WindowSeconds != 300 || !r.RecoverRate.Equal(decimal.RequireFromString("0.8"))) {
			t.Fatalf("unexpected mapped thresholds: %+v", r)
		}
	}
}
