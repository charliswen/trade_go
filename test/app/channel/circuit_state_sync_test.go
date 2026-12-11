package channel_test

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/app/channel/governor"
	"trade_go/pkg/hotcache"
)

// TestCircuitManualPubSub 验证广播只变更其他副本的同维度，旧 MID 复位也跨副本生效。
func TestCircuitManualPubSub(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	bus := hotcache.NewMemoryBroadcaster()
	origin, peer := hotcache.NewManager(bus), hotcache.NewManager(bus)
	first, second := governor.NewCircuitBreaker(nil), governor.NewCircuitBreaker(nil)
	governor.RegisterCircuitStateListener(origin, first)
	governor.RegisterCircuitStateListener(peer, second)
	origin.Start(ctx)
	defer origin.Stop()
	peer.Start(ctx)
	defer peer.Stop()

	cmd := governor.CircuitStateCommand{BizType: 1, ChannelCode: "CH", AccountID: 42, MethodCode: "CARD",
		Currency: "USD", State: governor.CircuitOpen, CooldownSeconds: 180, HalfOpenProbes: 5,
		RecoverRate: decimal.RequireFromString("0.80"), Reason: "人工熔断"}
	cmd.Apply(first)
	before := first.Snapshot(1, "CH", 42, "CARD", "USD")
	await := func(cmd governor.CircuitStateCommand, want governor.CircuitState) {
		t.Helper()
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			if err := governor.BroadcastCircuitState(ctx, origin, cmd); err != nil {
				t.Fatal(err)
			}
			if state := second.Snapshot(1, "CH", 42, "CARD", "USD").State; state == want {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatalf("peer did not transition to %s", want)
			case <-ticker.C:
			}
		}
	}
	await(cmd, governor.CircuitOpen)
	after := first.Snapshot(1, "CH", 42, "CARD", "USD")
	if after.State != before.State || !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("broadcast must not reapply state on origin: before=%+v after=%+v", before, after)
	}
	if snap := second.Snapshot(1, "CH", 42, "CARD", "EUR"); snap.State != governor.CircuitClosed {
		t.Fatalf("peer command modified a different currency: %+v", snap)
	}
	cmd.MethodCode, cmd.Currency, cmd.Reset = "", "", true
	await(cmd, governor.CircuitClosed)
}

// TestCircuitStateListenerKeepsStateOnCacheClear 验证通用缓存清理不会解除熔断。
func TestCircuitStateListenerKeepsStateOnCacheClear(t *testing.T) {
	breaker := governor.NewCircuitBreaker(nil)
	manager := hotcache.NewManager(nil)
	governor.RegisterCircuitStateListener(manager, breaker)
	breaker.SetState(1, "CH", 1, "CARD", "USD", governor.CircuitOpen, 180, 5, decimal.Zero, "人工熔断")
	manager.ApplyLocal(hotcache.InvalidationEvent{Scope: hotcache.ScopeAll})
	if snap := breaker.Snapshot(1, "CH", 1, "CARD", "USD"); snap.State != governor.CircuitOpen {
		t.Fatalf("cache flush must not close the circuit: %+v", snap)
	}
}
