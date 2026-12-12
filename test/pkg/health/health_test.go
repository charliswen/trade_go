package health_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"trade_go/pkg/health"
)

// TestProbeLivezAndReadyz 验证存活探针 /livez 与就绪探针 /readyz 在依赖健康及故障时的状态码切换（200 vs 503）。
func TestProbeLivezAndReadyz(t *testing.T) {
	p := health.NewProbe("trade-admin-api", time.Second)

	rec := httptest.NewRecorder()
	p.LivezHandler(rec, httptest.NewRequest(http.MethodGet, "/livez", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected /livez 200, got %d", rec.Code)
	}

	p.Register("mysql", func(ctx context.Context) error { return nil })
	rec = httptest.NewRecorder()
	p.ReadyzHandler(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected /readyz 200, got %d", rec.Code)
	}

	p.Register("redis", func(ctx context.Context) error { return errors.New("connection refused") })
	rec = httptest.NewRecorder()
	p.ReadyzHandler(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected /readyz 503 when dep fails, got %d", rec.Code)
	}

	// 验证 nil gRPC / zrpc 连接检查器必须返回错误防止假就绪
	if err := health.GRPCConnChecker("payin_rpc", nil)(context.Background()); err == nil {
		t.Fatal("expected nil grpc conn checker to return error")
	}
	if err := health.ZRPCClientChecker("payout_rpc", nil)(context.Background()); err == nil {
		t.Fatal("expected nil zrpc client checker to return error")
	}
}

// TestReadyzKeepsHealthyTradeRoutes 验证代付和非关键依赖同时掉线时，仍可接收代收流量。
func TestReadyzKeepsHealthyTradeRoutes(t *testing.T) {
	p := health.NewProbe("gateway", time.Second)
	unavailable := func(context.Context) error { return errors.New("unavailable") }
	p.RegisterOptional("merchant", unavailable)
	p.RegisterAlternative("trade", "payout", unavailable)
	p.RegisterAlternative("trade", "payin", func(context.Context) error { return nil })

	check := func(want int) {
		t.Helper()
		rec := httptest.NewRecorder()
		p.ReadyzHandler(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != want {
			t.Fatalf("readyz=%d, want %d, body=%s", rec.Code, want, rec.Body)
		}
	}
	check(http.StatusOK)
	p.RegisterAlternative("trade", "payin", unavailable)
	check(http.StatusServiceUnavailable)
}
