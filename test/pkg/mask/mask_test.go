package mask_test

import (
	"testing"

	"github.com/charliswen/trade_go/pkg/mask"
)

// TestMasking 验证银行卡号前 6 后 4 脱敏、邮箱脱敏以及嵌套 Map 中 CVV/密钥字段的递归擦除。
func TestMasking(t *testing.T) {
	if got := mask.CardPAN("4111 1111 1111 4242"); got != "411111******4242" {
		t.Fatalf("unexpected masked PAN: %s", got)
	}
	if got := mask.Email("alice@example.com"); got != "al***@example.com" {
		t.Fatalf("unexpected masked email: %s", got)
	}
	sanitized := mask.SanitizeMap(map[string]any{
		"order_no": "PI2612010001",
		"cvv":      "123",
		"nested":   map[string]any{"api_secret": "top-secret"},
	})
	if sanitized["cvv"] != "[REDACTED]" {
		t.Fatalf("expected cvv redacted: %+v", sanitized)
	}
	if sanitized["nested"].(map[string]any)["api_secret"] != "[REDACTED]" {
		t.Fatalf("expected nested api_secret redacted: %+v", sanitized)
	}
}
