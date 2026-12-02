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

// TestInverseAndCrossRateViaPivot 验证基准汇率 8 位高精度倒数与 USD 锚定交叉汇率换算及非正数拦截。
func TestInverseAndCrossRateViaPivot(t *testing.T) {
	five, _ := money.Parse("5.00000000")
	inv, err := money.InverseRate(five)
	if err != nil || inv.StringFixed(8) != "0.20000000" {
		t.Fatalf("unexpected inverse rate: %s err=%v", inv.StringFixed(8), err)
	}
	zero, _ := money.Parse("0")
	if _, err := money.InverseRate(zero); err == nil {
		t.Fatalf("expected error for zero fx rate")
	}

	eurPerUSD, _ := money.Parse("0.80")
	brlPerUSD, _ := money.Parse("5.00")
	cross, err := money.CrossRateViaPivot(eurPerUSD, brlPerUSD)
	if err != nil || cross.StringFixed(8) != "6.25000000" {
		t.Fatalf("unexpected cross rate: %s err=%v", cross.StringFixed(8), err)
	}
}
