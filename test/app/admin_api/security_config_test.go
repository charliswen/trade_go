package adminapi_test

import (
	"testing"

	"trade_go/app/admin_api/config"
	"trade_go/app/admin_api/svc"
)

// TestAdminAPISecurityConfigProFailFast 验证 admin_api 在 pro 模式下拒绝空密钥、短密钥和开发占位串，dev 模式下正常放行。
func TestAdminAPISecurityConfigProFailFast(t *testing.T) {
	var devCfg config.Config
	devCfg.Mode = "dev"
	devCfg.GatewayAuth.SigningKeys = map[string]string{"v1": "dev-only-change-me-32-bytes-minimum-key!"}
	if err := svc.ValidateSecurityConfig(devCfg); err != nil {
		t.Fatalf("dev mode should allow dev placeholder key, got %v", err)
	}

	var proEmpty config.Config
	proEmpty.Mode = "pro"
	if err := svc.ValidateSecurityConfig(proEmpty); err == nil {
		t.Fatal("pro mode must reject empty GatewayAuth.SigningKeys")
	}

	var proPlaceholder config.Config
	proPlaceholder.Mode = "pro"
	proPlaceholder.GatewayAuth.SigningKeys = map[string]string{"v1": "dev-only-change-me-32-bytes-minimum-key!"}
	if err := svc.ValidateSecurityConfig(proPlaceholder); err == nil {
		t.Fatal("pro mode must reject dev-only placeholder key")
	}

	var proShort config.Config
	proShort.Mode = "pro"
	proShort.GatewayAuth.SigningKeys = map[string]string{"v1": "too-short-secret"}
	if err := svc.ValidateSecurityConfig(proShort); err == nil {
		t.Fatal("pro mode must reject signing key shorter than 32 bytes")
	}

	var proValid config.Config
	proValid.Mode = "pro"
	proValid.GatewayAuth.SigningKeys = map[string]string{"v1": "prod-kms-injected-signing-key-9f8e7d6c5b4a3210"}
	if err := svc.ValidateSecurityConfig(proValid); err != nil {
		t.Fatalf("valid pro signing key should pass, got %v", err)
	}

	proValid.PlatformInternal.Enabled = true
	proValid.PlatformInternal.SigningKey = "dev-only-change-me-32-bytes-minimum-key!"
	if err := svc.ValidateSecurityConfig(proValid); err == nil {
		t.Fatal("pro mode must reject placeholder PlatformInternal.SigningKey when enabled")
	}
}
