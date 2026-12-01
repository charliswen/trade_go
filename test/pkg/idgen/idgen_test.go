package idgen_test

import (
	"strings"
	"testing"

	"github.com/charliswen/trade_go/pkg/idgen"
)

// TestGeneratorUniqueAndPrefixed 验证高密度连续发号时的业务前缀正确性与全局唯一性。
func TestGeneratorUniqueAndPrefixed(t *testing.T) {
	gen, err := idgen.NewGenerator(7)
	if err != nil {
		t.Fatalf("NewGenerator: %v", err)
	}
	seen := make(map[string]struct{}, 500)
	for i := 0; i < 500; i++ {
		id := gen.Next(idgen.PrefixPayin)
		if !strings.HasPrefix(id, idgen.PrefixPayin) {
			t.Fatalf("missing prefix: %s", id)
		}
		if _, dup := seen[id]; dup {
			t.Fatalf("duplicate id: %s", id)
		}
		seen[id] = struct{}{}
	}
}
