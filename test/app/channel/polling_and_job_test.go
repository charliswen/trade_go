package channel_test

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/channel/adapter/impls"
	"github.com/charliswen/trade_go/app/channel/governor"
	"github.com/charliswen/trade_go/app/channel/job/worker"
	"github.com/charliswen/trade_go/app/channel/router"
)

// TestWaterLevelPollingAndRouterDrainPriority 验证余额水位轮循纯领域裁决引擎与代付高水位优先消水排序不变量：
//   - 代收可用余额 >= polling_max 或 force_drain=true 时暂停代收分配，回落后自动恢复；
//   - 代付出款后余额跌破 polling_min 时保护性跳过；
//   - 代付命中自身高水位或被高水位代收户 linked_payout_account_id 关联时，在路由排序中优先于普通高权重候选。
func TestWaterLevelPollingAndRouterDrainPriority(t *testing.T) {
	cfg := governor.PollingAccountConfig{
		AccountID:         101,
		PollingMin:        decimal.RequireFromString("1000.00"),
		PollingMax:        decimal.RequireFromString("5000.00"),
		PollingRoundLimit: decimal.RequireFromString("3000.00"),
	}

	// 1. 代收达到 polling_max -> 跳过；回落至 4999.99 -> 恢复放行
	dHigh := governor.EvaluateWaterLevelPolling(1, cfg, true, decimal.RequireFromString("5000.00"), decimal.RequireFromString("100.00"), decimal.Zero, false)
	if !dHigh.SkipPayin || dHigh.Reason != "balance_reached_polling_max" {
		t.Fatalf("expected payin skip at polling_max, got %+v", dHigh)
	}
	dNormal := governor.EvaluateWaterLevelPolling(1, cfg, true, decimal.RequireFromString("4999.99"), decimal.RequireFromString("100.00"), decimal.Zero, false)
	if dNormal.SkipPayin {
		t.Fatalf("expected payin allowed below polling_max, got %+v", dNormal)
	}

	// 2. 开启强制消水 -> 代收暂停、代付优先消水
	forceCfg := cfg
	forceCfg.ForceDrain = true
	if d := governor.EvaluateWaterLevelPolling(1, forceCfg, true, decimal.RequireFromString("2000.00"), decimal.RequireFromString("100.00"), decimal.Zero, false); !d.SkipPayin {
		t.Fatalf("expected force_drain to skip payin, got %+v", d)
	}
	if d := governor.EvaluateWaterLevelPolling(2, forceCfg, true, decimal.RequireFromString("2000.00"), decimal.RequireFromString("100.00"), decimal.Zero, false); !d.PreferDrainPayout || d.SkipPayout {
		t.Fatalf("expected force_drain to prefer drain payout, got %+v", d)
	}

	// 3. 代付出款后余额跌破 polling_min 底线 -> 保护性跳过
	dLow := governor.EvaluateWaterLevelPolling(2, cfg, true, decimal.RequireFromString("1050.00"), decimal.RequireFromString("100.00"), decimal.Zero, true)
	if !dLow.SkipPayout || dLow.Reason != "balance_below_polling_min" {
		t.Fatalf("expected payout skip below polling_min floor, got %+v", dLow)
	}

	// 4. 被高水位代收户 linked_payout_account_id 关联的代付账户 -> 优先消水
	dLinked := governor.EvaluateWaterLevelPolling(2, cfg, true, decimal.RequireFromString("2500.00"), decimal.RequireFromString("100.00"), decimal.Zero, true)
	if !dLinked.PreferDrainPayout || dLinked.SkipPayout {
		t.Fatalf("expected linked draining payin to boost payout account, got %+v", dLinked)
	}

	// 5. 单轮累计切量上限拦截
	dRound := governor.EvaluateWaterLevelPolling(1, cfg, true, decimal.RequireFromString("2000.00"), decimal.RequireFromString("500.00"), decimal.RequireFromString("2600.00"), false)
	if !dRound.SkipPayin || dRound.Reason != "polling_round_limit_exceeded" {
		t.Fatalf("expected polling round limit skip, got %+v", dRound)
	}

	// 6. 路由排序验证：代付高水位消水候选应排在更高权重的普通候选之前
	pool := []router.ProductCandidate{
		{
			ChannelID: 1, ProductID: 1, ProductCode: "PO_NORMAL", AccountID: 1, ChannelCode: "CH_A", AccountCode: "ACC_A",
			MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", DefaultWeight: 900, ProductPriority: 10,
			ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true, DrainPriority: false,
		},
		{
			ChannelID: 2, ProductID: 2, ProductCode: "PO_DRAIN", AccountID: 2, ChannelCode: "CH_B", AccountCode: "ACC_B",
			MethodCode: "PIX", CountryCode: "BR", Currency: "BRL", DefaultWeight: 50, ProductPriority: 100,
			ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true, DrainPriority: true,
		},
	}
	res := router.EvaluateRoute(router.RouteInput{
		BizType: 2, MerchantID: 1001, MethodCode: "PIX", CountryCode: "BR", Currency: "BRL",
		Amount: decimal.RequireFromString("100.00"),
	}, pool, nil, nil)
	if len(res) != 2 || res[0].ProductCode != "PO_DRAIN" || !res[0].DrainPriority {
		t.Fatalf("expected PO_DRAIN first for payout drain priority, got %+v", res)
	}
}

// TestChannelJobPublishersBasic 验证 channel_job 的 LogPublisher 与 HTTPBridgePublisher 基础边界行为。
func TestChannelJobPublishersBasic(t *testing.T) {
	if err := (worker.LogPublisher{}).Publish(context.Background(), "trade.channel.balance_low", "ACC_1", []byte(`{"ok":true}`)); err != nil {
		t.Fatalf("LogPublisher failed: %v", err)
	}
	bridge := worker.NewHTTPBridgePublisher("", "", 0)
	if err := bridge.Publish(context.Background(), "trade.channel.balance_low", "ACC_1", []byte(`{}`)); err == nil {
		t.Fatal("expected HTTPBridgePublisher with empty endpoint to fail")
	}
}

// TestImplsAdapterRegistry 验证集中注册入口 impls.NewRegistry 可无冲突注册全部内置与真实上游适配器。
func TestImplsAdapterRegistry(t *testing.T) {
	reg, err := impls.NewRegistry()
	if err != nil {
		t.Fatalf("impls.NewRegistry failed: %v", err)
	}
	for _, code := range []string{"sandbox", "payplus"} {
		if _, ok := reg.Get(code); !ok {
			t.Fatalf("expected adapter %q to be registered", code)
		}
	}
}
