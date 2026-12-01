package money_test

import (
	"testing"

	"github.com/charliswen/trade_go/pkg/money"
)

// TestMinorUnitsAndProfitAndReserve 验证多币种精度（USD=2/JPY=0/KWD=3）最小单位换算、
// 平台净毛利公式以及带封顶上限的滚动保证金计算。
func TestMinorUnitsAndProfitAndReserve(t *testing.T) {
	usd, _ := money.Parse("123.45")
	minorUSD, err := money.ToMinorUnits(usd, 2)
	if err != nil || minorUSD != 12345 {
		t.Fatalf("USD minor units failed: %d, err=%v", minorUSD, err)
	}

	jpy, _ := money.Parse("5000")
	minorJPY, err := money.ToMinorUnits(jpy, 0)
	if err != nil || minorJPY != 5000 {
		t.Fatalf("JPY minor units failed: %d, err=%v", minorJPY, err)
	}

	kwd, _ := money.Parse("10.255")
	minorKWD, err := money.ToMinorUnits(kwd, 3)
	if err != nil || minorKWD != 10255 {
		t.Fatalf("KWD minor units failed: %d, err=%v", minorKWD, err)
	}

	inc, _ := money.Parse("10")
	cost, _ := money.Parse("6.5")
	comm, _ := money.Parse("1.2")
	reb, _ := money.Parse("0.3")
	if got := money.CalcFinalProfit(inc, cost, comm, reb); got.StringFixed(2) != "2.60" {
		t.Fatalf("unexpected profit: %s", got.String())
	}

	txAmt, _ := money.Parse("1000")
	rate, _ := money.Parse("0.10")
	cur, _ := money.Parse("450")
	capAmt, _ := money.Parse("500")
	if got := money.CalcRollingReserve(txAmt, rate, cur, capAmt); got.StringFixed(2) != "50.00" {
		t.Fatalf("unexpected capped reserve: %s", got.String())
	}
}
