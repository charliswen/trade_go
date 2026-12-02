package csvx_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charliswen/trade_go/pkg/csvx"
)

// TestCSVExportBOMAndFormulaInjectionDefense 验证财务 CSV 导出正确写入 UTF-8 BOM、
// 保留正常负数财务金额、并对公式注入载荷自动前置单引号中和。
func TestCSVExportBOMAndFormulaInjectionDefense(t *testing.T) {
	if csvx.EscapeCell("-120.50") != "-120.50" || csvx.EscapeCell("+50") != "+50" {
		t.Fatal("pure signed numbers should remain untouched")
	}
	for _, payload := range []string{"=CMD|' /C calc'!A0", "+1+1", "-2+3", "@SUM(1+1)", "\t=1+1"} {
		escaped := csvx.EscapeCell(payload)
		if !strings.HasPrefix(escaped, "'") {
			t.Fatalf("expected formula payload %q to be escaped with leading quote, got %q", payload, escaped)
		}
	}

	raw, err := csvx.EncodeBytes(
		[]string{"订单号", "金额", "备注"},
		[][]string{
			{"PO001", "-120.50", "=HYPERLINK(\"http://evil\")"},
		},
		true,
	)
	if err != nil {
		t.Fatalf("EncodeBytes failed: %v", err)
	}
	if !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("expected UTF-8 BOM prefix")
	}
	text := string(raw[3:])
	if !strings.Contains(text, "-120.50") || !strings.Contains(text, "'=HYPERLINK") {
		t.Fatalf("unexpected csv content: %s", text)
	}
}
