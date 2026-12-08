package adminapi_test

import (
	"strings"
	"testing"

	"trade_go/app/admin_api/handler"
	"trade_go/app/admin_api/svc"
)

func TestValidateRouteSpecsIncludesChannelTestRoutes(t *testing.T) {
	specs := handler.BuildRouteSpecs(&svc.ServiceContext{})
	if err := handler.ValidateRouteSpecs(specs); err != nil {
		t.Fatalf("ValidateRouteSpecs failed: %v", err)
	}

	requiredPaths := map[string]bool{
		"POST /v1/channels/test/payin":            false,
		"POST /v1/channels/test/payout":           false,
		"POST /v1/channels/test/query":            false,
		"POST /v1/channels/test/merchant-payin":   false,
		"POST /v1/channels/test/merchant-payout":  false,
		"POST /v1/channels/test/sandbox-callback": false,
	}
	for _, sp := range specs {
		key := sp.Method + " " + sp.Path
		if _, ok := requiredPaths[key]; ok {
			requiredPaths[key] = true
		}
	}
	for key, found := range requiredPaths {
		if !found {
			t.Errorf("expected route %s to be registered", key)
		}
	}
}

func TestGenTestOrderNo(t *testing.T) {
	a := handler.GenTestOrderNo("TEST_PI")
	b := handler.GenTestOrderNo("TEST_PI")
	if !strings.HasPrefix(a, "TEST_PI_") {
		t.Fatalf("expected TEST_PI_ prefix, got %q", a)
	}
	if a == "" || b == "" {
		t.Fatalf("generated order no must not be empty")
	}
}
