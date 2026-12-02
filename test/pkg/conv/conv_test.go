package conv_test

import (
	"encoding/json"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/pkg/conv"
)

// TestBasicConversionsAndMapHelpers 验证标量安全转换、无损 decimal 转换、动态 JSON Map 取值及 CSV 切片工具。
func TestBasicConversionsAndMapHelpers(t *testing.T) {
	if conv.ToString(json.Number("9007199254740993123")) != "9007199254740993123" {
		t.Fatal("ToString should preserve json.Number precision")
	}
	if conv.ToInt64(" 42 ", 0) != 42 || conv.ToInt64("bad", 9) != 9 {
		t.Fatal("ToInt64 mismatch")
	}
	if !conv.ToBool("yes", false) || conv.ToBool("off", true) || !conv.ToBool(json.Number("1"), false) {
		t.Fatal("ToBool mismatch")
	}

	d, err := conv.ToDecimal(json.Number("1234567890.123456"))
	if err != nil || !d.Equal(decimal.RequireFromString("1234567890.123456")) {
		t.Fatalf("ToDecimal precision mismatch: d=%s err=%v", d, err)
	}

	m := map[string]any{
		"order_no": "PI001",
		"amount":   "250.50",
		"retries":  json.Number("3"),
		"is_3ds":   "true",
		"paid_at":  "2026-12-02 18:00:00",
	}
	if conv.MapString(m, "order_no") != "PI001" ||
		!conv.MapDecimal(m, "amount").Equal(decimal.RequireFromString("250.50")) ||
		conv.MapInt64(m, "retries", 0) != 3 ||
		!conv.MapBool(m, "is_3ds", false) {
		t.Fatal("Map* helpers mismatch")
	}
	paid := conv.MapTime(m, "paid_at", "Asia/Shanghai")
	if paid == nil || paid.Hour() != 10 {
		t.Fatalf("MapTime timezone conversion failed: %v", paid)
	}

	// CSV 去重保序与指针/Null 辅助
	slice := conv.CSVToSlice(" USD, BRL ; USD\nEUR ")
	if len(slice) != 3 || conv.SliceToCSV(slice) != "USD,BRL,EUR" {
		t.Fatalf("CSV helpers mismatch: %+v", slice)
	}
	if p := conv.Ptr("hello"); conv.ValOr(p, "") != "hello" || conv.ValOr[string](nil, "fallback") != "fallback" {
		t.Fatal("Ptr/ValOr mismatch")
	}
	if !conv.NullString("x").Valid || conv.NullString("").Valid {
		t.Fatal("NullString mismatch")
	}
}
