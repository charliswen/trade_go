package health_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/charliswen/trade_go/pkg/health"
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
}
