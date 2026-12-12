package logic

import (
	"testing"
	"time"
)

// TestParsePayoutQueryTime 验证代付列表服务端时间筛选支持 RFC3339、标准日期时间及纯日期起止边界。
func TestParsePayoutQueryTime(t *testing.T) {
	if _, ok := parsePayoutQueryTime("", false); ok {
		t.Fatalf("empty string should return ok=false")
	}
	t1, ok := parsePayoutQueryTime("2026-12-12T08:30:00Z", false)
	if !ok || !t1.Equal(time.Date(2026, 12, 12, 8, 30, 0, 0, time.UTC)) {
		t.Fatalf("unexpected RFC3339 parse result: %v (ok=%v)", t1, ok)
	}
	tStart, ok := parsePayoutQueryTime("2026-12-12", false)
	if !ok || !tStart.Equal(time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected date start result: %v (ok=%v)", tStart, ok)
	}
	tEnd, ok := parsePayoutQueryTime("2026-12-12", true)
	if !ok || !tEnd.Equal(time.Date(2026, 12, 12, 23, 59, 59, 0, time.UTC)) {
		t.Fatalf("unexpected date end result: %v (ok=%v)", tEnd, ok)
	}
}
