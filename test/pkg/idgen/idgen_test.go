package idgen_test

import (
	"strings"
	"testing"

	"trade_go/pkg/idgen"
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

// TestProductionGeneratorRequiresNode 验证生产副本必须显式配置合法节点号，业务单号沿用原格式。
func TestProductionGeneratorRequiresNode(t *testing.T) {
	t.Setenv("TRADE_IDGEN_NODE_ID", "")
	if _, err := idgen.NewServiceGenerator(5, "pro"); err == nil {
		t.Fatal("missing production node accepted")
	}
	t.Setenv("TRADE_IDGEN_NODE_ID", "1024")
	if _, err := idgen.NewServiceGenerator(5, "pro"); err == nil {
		t.Fatal("out-of-range node accepted")
	}
	t.Setenv("TRADE_IDGEN_NODE_ID", "27")
	gen, err := idgen.NewServiceGenerator(5, "pro")
	if err != nil {
		t.Fatal(err)
	}
	id := gen.Next(idgen.PrefixPayout)
	if len(id) != 24 || id[16:20] != "0027" {
		t.Fatalf("unexpected payout number %s", id)
	}
}
