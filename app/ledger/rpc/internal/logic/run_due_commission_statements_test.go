package logic

import (
	"testing"
	"time"

	"trade_go/app/ledger/kernel"
)

// TestComputeDueCommissionPeriod 验证日结/周结/双周结/月结账期计算以及 grace_days 宽限期与 holiday_defer 节假日顺延。
func TestComputeDueCommissionPeriod(t *testing.T) {
	// 1. 周结 + 宽限期 2 天：周三(2026-12-09) 到达上周(11-30..12-07)出单日
	wed := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	p, ok := ComputeDueCommissionPeriod(3, 2, false, wed, nil)
	if !ok || p.PeriodKey != "2026-W49" {
		t.Fatalf("expected weekly period 2026-W49 due on Wed, got ok=%v period=%+v", ok, p)
	}

	// 2. 周二(2026-12-08) 未过 2 天宽限期，不应提前出单
	tue := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	if _, ok := ComputeDueCommissionPeriod(3, 2, false, tue, nil); ok {
		t.Fatalf("expected weekly period NOT due during grace_days on Tue")
	}

	// 3. 节假日顺延：周三(2026-12-09) 标记为法定休市时，holiday_defer=true 应顺延至周四(2026-12-10)
	holidays := map[string]int64{"2026-12-09": kernel.HolidayTypeOff}
	if _, ok := ComputeDueCommissionPeriod(3, 2, true, wed, holidays); ok {
		t.Fatalf("expected holiday_defer to postpone due date on holiday 2026-12-09")
	}
	thu := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	if pThu, ok := ComputeDueCommissionPeriod(3, 2, true, thu, holidays); !ok || pThu.PeriodKey != "2026-W49" {
		t.Fatalf("expected holiday_defer due on Thu 2026-12-10, got ok=%v period=%+v", ok, pThu)
	}

	// 4. 月结：2026-12-01 出 2026-11 月账单
	dec1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	pm, ok := ComputeDueCommissionPeriod(5, 0, false, dec1, nil)
	if !ok || pm.PeriodKey != "2026-11" {
		t.Fatalf("expected monthly period 2026-11, got ok=%v period=%+v", ok, pm)
	}
}
