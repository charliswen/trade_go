package adminapi_test

import (
	"strings"
	"testing"

	"github.com/charliswen/trade_go/app/admin_api/perm"
)

// TestCatalogIntegrity 校验收单权限码权威目录（perm.Catalog）的完整性：
// 非空、统一以 acquiring. 开头、无重复编码、名称与模块非空，且全部能通过 IsRegistered 索引命中。
func TestCatalogIntegrity(t *testing.T) {
	if len(perm.Catalog) == 0 {
		t.Fatal("permission catalog must not be empty")
	}
	seen := make(map[string]struct{}, len(perm.Catalog))
	for _, item := range perm.Catalog {
		if !strings.HasPrefix(item.Code, "acquiring.") {
			t.Fatalf("permission code %q must start with acquiring.", item.Code)
		}
		if item.Name == "" || item.Module == "" {
			t.Fatalf("permission %q must have non-empty Name and Module", item.Code)
		}
		if _, dup := seen[item.Code]; dup {
			t.Fatalf("duplicate permission code in Catalog: %q", item.Code)
		}
		seen[item.Code] = struct{}{}
		if !perm.IsRegistered(item.Code) {
			t.Fatalf("IsRegistered(%q) returned false", item.Code)
		}
	}
}
