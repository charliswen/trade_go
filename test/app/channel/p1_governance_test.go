package channel_test

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/app/channel/governor"
	"trade_go/app/channel/router"
)

// TestCircuitBreakerSnapshotsForceStateAndHalfOpenTransition 验证 P1 熔断实时看板与手动操控能力：
// 1. ForceState 支持人工熔断（OPEN）、人工半开探活（HALF_OPEN）与人工恢复（CLOSED）；
// 2. ListSnapshots 支持按业务方向、通道编码与熔断状态过滤，并准确返回冷却剩余秒数与半开探活目标；
// 3. Evaluate 在冷却到期自动切入 HALF_OPEN 时输出 Transition 事件以便落库审计日志。
func TestCircuitBreakerSnapshotsForceStateAndHalfOpenTransition(t *testing.T) {
	now := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	cb := governor.NewCircuitBreaker(func() time.Time { return now })

	// 1. 人工强制熔断 OPEN（冷却 120s，半开 2 笔）
	trOpen := cb.ForceState(1, "CH_PAYPLUS", 101, governor.CircuitOpen, 120, 2, "upstream outage")
	if !trOpen.Changed || trOpen.FromState != governor.CircuitClosed || trOpen.ToState != governor.CircuitOpen {
		t.Fatalf("unexpected ForceState OPEN transition: %+v", trOpen)
	}

	// 推进 30s，检查实时看板快照与剩余冷却秒数（90s）
	now = now.Add(30 * time.Second)
	snaps := cb.ListSnapshots(1, "ch_payplus", "OPEN")
	if len(snaps) != 1 || snaps[0].State != governor.CircuitOpen || snaps[0].CooldownRemainSec != 90 || snaps[0].HalfOpenTarget != 2 {
		t.Fatalf("unexpected ListSnapshots OPEN: %+v", snaps)
	}

	// 2. 冷却到期后调用 Evaluate 应自动切入 HALF_OPEN 并输出 Transition 事件
	now = now.Add(95 * time.Second)
	dec := cb.Evaluate(1, "CH_PAYPLUS", 101)
	if dec.State != governor.CircuitHalfOpen || dec.Blocked {
		t.Fatalf("expected HALF_OPEN allowed after cooldown, got %+v", dec)
	}
	if dec.Transition == nil || !dec.Transition.Changed || dec.Transition.FromState != governor.CircuitOpen || dec.Transition.ToState != governor.CircuitHalfOpen {
		t.Fatalf("expected OPEN -> HALF_OPEN Transition event, got %+v", dec.Transition)
	}

	// 3. 人工切为 HALF_OPEN（另一通道）与人工恢复 CLOSED
	trHalf := cb.ForceState(2, "CH_ADYEN", 202, governor.CircuitHalfOpen, 60, 4, "manual probe")
	if !trHalf.Changed || trHalf.ToState != governor.CircuitHalfOpen {
		t.Fatalf("unexpected ForceState HALF_OPEN: %+v", trHalf)
	}
	allHalf := cb.ListSnapshots(0, "", "HALF_OPEN")
	if len(allHalf) != 2 {
		t.Fatalf("expected 2 HALF_OPEN snapshots, got %+v", allHalf)
	}

	trClose := cb.ForceState(1, "CH_PAYPLUS", 101, governor.CircuitClosed, 0, 0, "manual recover")
	if !trClose.Changed || trClose.ToState != governor.CircuitClosed {
		t.Fatalf("unexpected ForceState CLOSED: %+v", trClose)
	}
	if left := cb.ListSnapshots(1, "CH_PAYPLUS", ""); len(left) != 0 {
		t.Fatalf("expected CH_PAYPLUS removed from active buckets after CLOSED, got %+v", left)
	}
}

// TestProductLevelWeightRouting 验证同账号下不同产品档位可独立配置路由权重（越大占比越高）。
func TestProductLevelWeightRouting(t *testing.T) {
	pool := []router.ProductCandidate{
		{
			ProductID:              1,
			ProductCode:            "PROD_LOW_WEIGHT",
			AccountID:              10,
			ChannelCode:            "CH_A",
			AccountCode:            "MID_A",
			AdapterCode:            "sandbox",
			SupportedCountriesCSV:  "US",
			SupportedCurrenciesCSV: "USD",
			MethodCode:             "CARD",
			CountryCode:            "US",
			Currency:               "USD",
			ProductPriority:        100,
			DefaultWeight:          20,
			ChannelEnabled:         true,
			AccountEnabled:         true,
			ProductEnabled:         true,
		},
		{
			ProductID:              2,
			ProductCode:            "PROD_HIGH_WEIGHT",
			AccountID:              10,
			ChannelCode:            "CH_A",
			AccountCode:            "MID_A",
			AdapterCode:            "sandbox",
			SupportedCountriesCSV:  "US",
			SupportedCurrenciesCSV: "USD",
			MethodCode:             "CARD",
			CountryCode:            "US",
			Currency:               "USD",
			ProductPriority:        100,
			DefaultWeight:          80,
			ChannelEnabled:         true,
			AccountEnabled:         true,
			ProductEnabled:         true,
		},
	}

	cands := router.EvaluateRoute(router.RouteInput{
		BizType:     1,
		MethodCode:  "CARD",
		CountryCode: "US",
		Currency:    "USD",
		Amount:      decimal.RequireFromString("100"),
	}, pool, nil, nil)
	if len(cands) != 2 || cands[0].ProductCode != "PROD_HIGH_WEIGHT" || cands[0].EffectiveWeight != 80 {
		t.Fatalf("expected higher product-level weight to rank first, got %+v", cands)
	}
}
