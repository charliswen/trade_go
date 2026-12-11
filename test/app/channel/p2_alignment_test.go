package channel_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/app/channel/governor"
	"trade_go/app/channel/router"
)

// TestRouteRuleAppTargetAndMCCMatching 验证 P2 路由规则补全：
// 1. TargetType=4（应用级 App）优先级高于 TargetType=3（商户级）与策略模板；
// 2. MCC 字段在独立规则与策略模板规则中均可精准匹配行业并拦截不匹配请求。
func TestRouteRuleAppTargetAndMCCMatching(t *testing.T) {
	pool := []router.ProductCandidate{
		{
			ProductID: 1, ProductCode: "P_GENERAL", AccountID: 11, ChannelCode: "CH_GEN", AccountCode: "ACC_GEN",
			AdapterCode: "sandbox", SupportedCountriesCSV: "US", SupportedCurrenciesCSV: "USD",
			MethodCode: "CARD_VISA", CountryCode: "US", Currency: "USD", DefaultWeight: 100,
			ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true,
		},
		{
			ProductID: 2, ProductCode: "P_GAMING", AccountID: 12, ChannelCode: "CH_GAME", AccountCode: "ACC_GAME",
			AdapterCode: "sandbox", SupportedCountriesCSV: "US", SupportedCurrenciesCSV: "USD",
			MethodCode: "CARD_VISA", CountryCode: "US", Currency: "USD", DefaultWeight: 100,
			ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true,
		},
		{
			ProductID: 3, ProductCode: "P_APP_VIP", AccountID: 13, ChannelCode: "CH_VIP", AccountCode: "ACC_VIP",
			AdapterCode: "sandbox", SupportedCountriesCSV: "US", SupportedCurrenciesCSV: "USD",
			MethodCode: "CARD_VISA", CountryCode: "US", Currency: "USD", DefaultWeight: 100,
			ChannelEnabled: true, AccountEnabled: true, ProductEnabled: true,
		},
	}

	standaloneRules := []router.RouteRuleSpec{
		{
			RuleID: 1, RuleCode: "R_MCH_7995", RuleName: "商户游戏 MCC 专属",
			TargetType: 3, TargetID: 1001, MethodCode: "CARD_VISA", Currency: "USD", MCC: "7995",
			Strategy: router.RouteStrategyPriority, Priority: 10,
			Targets: []router.RouteRuleTargetSpec{{ProductID: 2, AccountID: 12, ChannelCode: "CH_GAME", Sort: 1}},
		},
		{
			RuleID: 2, RuleCode: "R_APP_9001", RuleName: "指定应用 VIP 路由",
			TargetType: 4, TargetID: 9001, MethodCode: "CARD_VISA", Currency: "USD",
			Strategy: router.RouteStrategyPriority, Priority: 50,
			Targets: []router.RouteRuleTargetSpec{{ProductID: 3, AccountID: 13, ChannelCode: "CH_VIP", Sort: 1}},
		},
	}

	// 1. 传入 AppID=9001 时，TargetType=4（APP_RULE）应优先于 TargetType=3（MERCHANT_RULE）
	simApp := router.EvaluateRouteWithPolicy(router.RouteInput{
		BizType: 1, MerchantID: 1001, AppID: 9001, MethodCode: "CARD_VISA", CountryCode: "US", Currency: "USD",
		MCC: "7995", Amount: decimal.RequireFromString("50"),
	}, pool, nil, standaloneRules, nil, nil, nil, true)
	if simApp.HitSource != "APP_RULE" || simApp.HitRuleCode != "R_APP_9001" || len(simApp.Candidates) == 0 || simApp.Candidates[0].ProductCode != "P_APP_VIP" {
		t.Fatalf("expected APP_RULE R_APP_9001 -> P_APP_VIP, got %+v", simApp)
	}

	// 2. 不命中 AppID 但命中 MCC=7995 时，应命中商户级 MCC 规则
	simMCC := router.EvaluateRouteWithPolicy(router.RouteInput{
		BizType: 1, MerchantID: 1001, AppID: 9999, MethodCode: "CARD_VISA", CountryCode: "US", Currency: "USD",
		MCC: "7995", Amount: decimal.RequireFromString("50"),
	}, pool, nil, standaloneRules, nil, nil, nil, true)
	if simMCC.HitSource != "MERCHANT_RULE" || simMCC.HitRuleCode != "R_MCH_7995" || simMCC.Candidates[0].ProductCode != "P_GAMING" {
		t.Fatalf("expected MERCHANT_RULE R_MCH_7995 -> P_GAMING, got %+v", simMCC)
	}

	// 3. MCC 不匹配（5411 != 7995）时，不应命中 MCC 规则，回落默认产品池
	simOtherMCC := router.EvaluateRouteWithPolicy(router.RouteInput{
		BizType: 1, MerchantID: 1001, AppID: 9999, MethodCode: "CARD_VISA", CountryCode: "US", Currency: "USD",
		MCC: "5411", Amount: decimal.RequireFromString("50"),
	}, pool, nil, standaloneRules, nil, nil, nil, true)
	if simOtherMCC.HitSource != "PRODUCT_DEFAULT" {
		t.Fatalf("expected MCC mismatch to skip R_MCH_7995 and fall back to PRODUCT_DEFAULT, got %+v", simOtherMCC)
	}
}

type memSharedCircuitStore struct {
	mu   sync.Mutex
	data map[string]governor.CircuitStateRecord
}

func newMemSharedCircuitStore() *memSharedCircuitStore {
	return &memSharedCircuitStore{data: make(map[string]governor.CircuitStateRecord)}
}

func (m *memSharedCircuitStore) key(b int64, c string, a int64) string {
	return fmt.Sprintf("%d:%s:%d", b, c, a)
}

func (m *memSharedCircuitStore) SaveState(_ context.Context, rec governor.CircuitStateRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[m.key(rec.BizType, rec.ChannelCode, rec.AccountID)] = rec
	return nil
}

func (m *memSharedCircuitStore) DeleteState(_ context.Context, bizType int64, ch string, accID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, m.key(bizType, ch, accID))
	return nil
}

func (m *memSharedCircuitStore) LoadState(_ context.Context, bizType int64, ch string, accID int64) (*governor.CircuitStateRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.data[m.key(bizType, ch, accID)]
	if !ok {
		return nil, nil
	}
	cp := rec
	return &cp, nil
}

func (m *memSharedCircuitStore) ListStates(_ context.Context) ([]governor.CircuitStateRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]governor.CircuitStateRecord, 0, len(m.data))
	for _, v := range m.data {
		out = append(out, v)
	}
	return out, nil
}

type memSharedCounterStore struct {
	mu   sync.Mutex
	vals map[string]uint64
}

func newMemSharedCounterStore() *memSharedCounterStore {
	return &memSharedCounterStore{vals: make(map[string]uint64)}
}

func (m *memSharedCounterStore) Incr(_ context.Context, key string, _ time.Duration) (uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur := m.vals[key]
	m.vals[key] = cur + 1
	return cur, nil
}

func (m *memSharedCounterStore) Get(_ context.Context, key string) (uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.vals[key], nil
}

// TestMultiReplicaSharedCircuitAndDispatchStore 验证多副本共享熔断状态、分布式轮询/加权游标与 QuotaTracker.GetDailyUsed。
func TestMultiReplicaSharedCircuitAndDispatchStore(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	sharedCB := newMemSharedCircuitStore()
	cbA := governor.NewCircuitBreaker(func() time.Time { return now })
	cbB := governor.NewCircuitBreaker(func() time.Time { return now })
	cbA.SetStateStore(sharedCB)
	cbB.SetStateStore(sharedCB)

	// 副本 A 手动熔断 OPEN -> 副本 B 立即拦截并在看板可见
	cbA.ForceState(1, "CH_SHARED", 55, governor.CircuitOpen, 180, 3, "replica A outage")
	if decB := cbB.Evaluate(1, "CH_SHARED", 55); !decB.Blocked || decB.State != governor.CircuitOpen {
		t.Fatalf("expected replica B to observe OPEN circuit from shared store, got %+v", decB)
	}
	if snapsB := cbB.ListSnapshots(1, "CH_SHARED", "OPEN"); len(snapsB) != 1 {
		t.Fatalf("expected replica B ListSnapshots to include shared OPEN bucket, got %+v", snapsB)
	}

	// 副本 A 与副本 B 共享分布式轮询计数器：交替调用严格按 0 -> 1 -> 2 -> 0 递增，且 dryRun 不递增游标
	sharedCounter := newMemSharedCounterStore()
	dsA := router.NewDispatchState()
	dsB := router.NewDispatchState()
	dsA.SetCounterStore(sharedCounter)
	dsB.SetCounterStore(sharedCounter)

	if i0 := dsA.NextRoundRobin("k1", 3, false); i0 != 0 {
		t.Fatalf("expected 0, got %d", i0)
	}
	if iDry := dsB.NextRoundRobin("k1", 3, true); iDry != 1 {
		t.Fatalf("expected dryRun peek 1, got %d", iDry)
	}
	if i1 := dsB.NextRoundRobin("k1", 3, false); i1 != 1 {
		t.Fatalf("expected replica B to advance to 1, got %d", i1)
	}
	if i2 := dsA.NextRoundRobin("k1", 3, false); i2 != 2 {
		t.Fatalf("expected replica A to advance to 2, got %d", i2)
	}

	// QuotaTracker.GetDailyUsed 精确返回累计日限额
	qt := governor.NewQuotaTracker(nil, func() time.Time { return now })
	ctx := context.Background()
	if err := qt.RecordUsage(ctx, governor.QuotaScopeAccount, 77, "Local", decimal.RequireFromString("250.50")); err != nil {
		t.Fatalf("RecordUsage failed: %v", err)
	}
	used, err := qt.GetDailyUsed(ctx, governor.QuotaScopeAccount, 77, "Local")
	if err != nil || !used.Equal(decimal.RequireFromString("250.50")) {
		t.Fatalf("expected daily used 250.50, got %s err=%v", used.String(), err)
	}
}

// TestMultiReplicaCircuitDimensions 验证共享状态不会串币种，恢复后其他副本不会保留旧状态。
func TestMultiReplicaCircuitDimensions(t *testing.T) {
	shared := &dimensionCircuitStore{newMemSharedCircuitStore()}
	first, second := governor.NewCircuitBreaker(nil), governor.NewCircuitBreaker(nil)
	first.SetStateStore(shared)
	second.SetStateStore(shared)
	first.SetState(1, "CH", 42, "CARD", "USD", governor.CircuitOpen, 120, 2, decimal.Zero, "USD outage")
	first.SetState(1, "CH", 42, "CARD", "EUR", governor.CircuitOpen, 120, 2, decimal.Zero, "EUR outage")
	if err := second.SyncFromStore(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := second.Snapshot(1, "CH", 42, "CARD", "USD"); got.State != governor.CircuitOpen || got.Reason != "USD outage" {
		t.Fatalf("USD snapshot = %+v", got)
	}
	first.Reset(1, "CH", 42, "CARD", "USD", "recovered")
	if got := second.Evaluate(1, "CH", 42, "CARD", "USD"); got.Blocked {
		t.Fatalf("USD should be recovered: %+v", got)
	}
	if got := second.Evaluate(1, "CH", 42, "CARD", "EUR"); !got.Blocked {
		t.Fatalf("EUR should remain open: %+v", got)
	}
}

type dimensionCircuitStore struct{ *memSharedCircuitStore }

func (m *dimensionCircuitStore) SaveState(_ context.Context, rec governor.CircuitStateRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[m.key(rec.BizType, rec.ChannelCode+":"+rec.MethodCode+":"+rec.Currency, rec.AccountID)] = rec
	return nil
}

func (m *dimensionCircuitStore) LoadDimensionState(ctx context.Context, bizType int64, ch string, accID int64, method, currency string) (*governor.CircuitStateRecord, error) {
	return m.LoadState(ctx, bizType, ch+":"+method+":"+currency, accID)
}

func (m *dimensionCircuitStore) DeleteDimensionState(ctx context.Context, bizType int64, ch string, accID int64, method, currency string) error {
	return m.DeleteState(ctx, bizType, ch+":"+method+":"+currency, accID)
}
