package ops_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"trade_go/app/ops/domain"
	"trade_go/app/ops/model"
	"trade_go/pkg/hotcache"
	"trade_go/pkg/httpx"
)

// TestResolveDefaultDomainsPriority 验证五类域名按「国家主域 > 国家备域 > 全球主域 > 全球备域」确定性解析，且自动忽略停用域名。
func TestResolveDefaultDomainsPriority(t *testing.T) {
	rows := []model.TOpsDomain{
		{Id: 1, DomainName: "cb-global-bak", DomainType: domain.TypeCallback, DomainUrl: "https://cb-bak.tradego.io/", CountryCode: "", IsDefault: 0, Status: 1},
		{Id: 2, DomainName: "cb-global-pri", DomainType: domain.TypeCallback, DomainUrl: "https://cb.tradego.io/", CountryCode: "", IsDefault: 1, Status: 1},
		{Id: 3, DomainName: "cb-br-disabled", DomainType: domain.TypeCallback, DomainUrl: "https://cb-br-off.tradego.io", CountryCode: "BR", IsDefault: 1, Status: 2},
		{Id: 4, DomainName: "cb-br-bak", DomainType: domain.TypeCallback, DomainUrl: "https://cb-br-bak.tradego.io", CountryCode: "BR", IsDefault: 0, Status: 1},
		{Id: 5, DomainName: "cb-br-pri", DomainType: domain.TypeCallback, DomainUrl: "https://cb-br.tradego.io", CountryCode: "BR", IsDefault: 1, Status: 1},
		{Id: 6, DomainName: "ret-global", DomainType: domain.TypeReturn, DomainUrl: "https://ret.tradego.io", CountryCode: "", IsDefault: 1, Status: 1},
		{Id: 7, DomainName: "pay-global", DomainType: domain.TypeCheckout, DomainUrl: "https://pay.tradego.io", CountryCode: "", IsDefault: 1, Status: 1},
		{Id: 8, DomainName: "api-global", DomainType: domain.TypeGateway, DomainUrl: "https://api.tradego.io", CountryCode: "", IsDefault: 1, Status: 1},
		{Id: 9, DomainName: "login-global", DomainType: domain.TypeLogin, DomainUrl: "https://admin.tradego.io", CountryCode: "", IsDefault: 1, Status: 1},
	}

	brEff := domain.ResolveDefaultDomainsFromRows(rows, "br")
	if brEff.CallbackDomain != "https://cb-br.tradego.io" {
		t.Fatalf("expected BR primary callback domain, got %q", brEff.CallbackDomain)
	}
	if brEff.ReturnDomain != "https://ret.tradego.io" ||
		brEff.CheckoutDomain != "https://pay.tradego.io" ||
		brEff.GatewayDomain != "https://api.tradego.io" ||
		brEff.LoginDomain != "https://admin.tradego.io" {
		t.Fatalf("unexpected BR fallback domains: %+v", brEff)
	}

	globalEff := domain.ResolveDefaultDomainsFromRows(rows, "")
	if globalEff.CallbackDomain != "https://cb.tradego.io" {
		t.Fatalf("expected global primary callback domain, got %q", globalEff.CallbackDomain)
	}
}

// TestValidateDomainURLAndSSRFGuard 验证域名规范化、生产环境强制 HTTPS 及 SSRF 拦截（回环/私网/云元数据）。
func TestValidateDomainURLAndSSRFGuard(t *testing.T) {
	got, err := domain.ValidateURL("CB.TradeGo.IO/", "pro", false)
	if err != nil || got != "https://cb.tradego.io" {
		t.Fatalf("expected normalized https://cb.tradego.io, got %q err=%v", got, err)
	}

	blocked := []string{
		"http://cb.tradego.io",
		"https://127.0.0.1",
		"https://169.254.169.254/latest/meta-data",
		"https://10.0.0.8",
		"https://localhost:8443",
		"https://metadata.google.internal",
	}
	for _, raw := range blocked {
		if _, err := domain.ValidateURL(raw, "pro", false); err == nil {
			t.Fatalf("expected %q to be rejected in pro mode", raw)
		}
		probe := domain.Probe(context.Background(), raw, "", httpx.OutboundURLOptionsForMode("pro", false), time.Second, 30)
		if probe.Reachable || probe.CheckStatus != domain.CheckStatusFailed {
			t.Fatalf("expected Probe to block %q, got %+v", raw, probe)
		}
	}
}

// TestClassifyDomainSSLStatus 验证域名健康分类逻辑（UNVERIFIED / WARN / OK）。
func TestClassifyDomainSSLStatus(t *testing.T) {
	cases := []struct {
		name string
		row  model.TOpsDomain
		want string
	}{
		{
			name: "unchecked",
			row:  model.TOpsDomain{DnsVerified: 0, LastCheckStatus: domain.CheckStatusUnchecked},
			want: "UNVERIFIED",
		},
		{
			name: "ssl expiring soon",
			row:  model.TOpsDomain{DnsVerified: 1, LastCheckStatus: domain.CheckStatusHealthy, SslDaysLeft: 12},
			want: "WARN",
		},
		{
			name: "last check failed",
			row:  model.TOpsDomain{DnsVerified: 1, LastCheckStatus: domain.CheckStatusFailed, SslDaysLeft: 80},
			want: "WARN",
		},
		{
			name: "healthy",
			row:  model.TOpsDomain{DnsVerified: 1, LastCheckStatus: domain.CheckStatusHealthy, SslDaysLeft: 82},
			want: "OK",
		},
	}
	for _, tc := range cases {
		if got := domain.ClassifySSLStatus(&tc.row, 30); got != tc.want {
			t.Fatalf("case %s: want %s, got %s", tc.name, tc.want, got)
		}
	}
}

// TestValidateConfigValue 验证全局 KV 参数类型校验器（string / int / bool / json）。
func TestValidateConfigValue(t *testing.T) {
	if err := domain.ValidateConfigValue("int", "42"); err != nil {
		t.Fatalf("valid int rejected: %v", err)
	}
	if err := domain.ValidateConfigValue("int", "abc"); err == nil {
		t.Fatal("invalid int accepted")
	}
	if err := domain.ValidateConfigValue("bool", "true"); err != nil {
		t.Fatalf("valid bool rejected: %v", err)
	}
	if err := domain.ValidateConfigValue("bool", "maybe"); err == nil {
		t.Fatal("invalid bool accepted")
	}
	if err := domain.ValidateConfigValue("json", `{"enabled":true}`); err != nil {
		t.Fatalf("valid json rejected: %v", err)
	}
	if err := domain.ValidateConfigValue("json", `{bad`); err == nil {
		t.Fatal("invalid json accepted")
	}
}

// TestCrossServiceDomainHotInvalidation 验证 ops-rpc 通过共享 Pub/Sub 频道广播 domain 失效事件后，订阅端缓存毫秒级切换新域名。
func TestCrossServiceDomainHotInvalidation(t *testing.T) {
	bus := hotcache.NewMemoryBroadcaster()
	defer func() { _ = bus.Close() }()

	var version atomic.Int32
	version.Store(1)

	subscriberMgr := hotcache.NewManager(bus)
	domainCache := hotcache.New[domain.EffectiveDomains](hotcache.Options{L1TTL: 5 * time.Minute})
	subscriberMgr.Register("domain", domainCache)
	// Start 异步建立订阅，先确认订阅在线，再发布需要验证的单次业务事件。
	ready := make(domainSubscriptionReady, 1)
	subscriberMgr.Register("test_ready", ready)
	subscriberMgr.Start(context.Background())
	defer subscriberMgr.Stop()

	loader := func(context.Context) (domain.EffectiveDomains, error) {
		if version.Load() == 1 {
			return domain.EffectiveDomains{CallbackDomain: "https://cb-v1.tradego.io"}, nil
		}
		return domain.EffectiveDomains{CallbackDomain: "https://cb-v2.tradego.io"}, nil
	}

	eff1, err := domainCache.GetOrLoad(context.Background(), "GLOBAL", loader)
	if err != nil || eff1.CallbackDomain != "https://cb-v1.tradego.io" {
		t.Fatalf("expected v1 cached domain, got %+v err=%v", eff1, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
waitReady:
	for {
		if err := bus.Publish(ctx, hotcache.InvalidationEvent{Scope: "test_ready"}); err != nil {
			t.Fatalf("publish readiness probe: %v", err)
		}
		select {
		case <-ready:
			break waitReady
		case <-ctx.Done():
			t.Fatal("subscriber did not start")
		case <-ticker.C:
		}
	}

	version.Store(2)
	if err := bus.Publish(context.Background(), hotcache.InvalidationEvent{
		Scope:    "domain",
		Reason:   "ops:upsert_domain",
		AtUnixMs: time.Now().UnixMilli(),
	}); err != nil {
		t.Fatalf("publish invalidation failed: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		eff2, _ := domainCache.GetOrLoad(context.Background(), "GLOBAL", loader)
		if eff2.CallbackDomain == "https://cb-v2.tradego.io" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("subscriber domain cache did not reload v2 after ops broadcast")
}

// domainSubscriptionReady 标记内存总线已经投递到真实订阅处理器。
type domainSubscriptionReady chan struct{}

func (r domainSubscriptionReady) DeleteLocal(string) { r.ClearLocal() }

func (r domainSubscriptionReady) ClearLocal() {
	select {
	case r <- struct{}{}:
	default:
	}
}
