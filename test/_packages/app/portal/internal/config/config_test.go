package config

import "testing"

// TestValidateConfigProMode 验证 portal 在 Mode == "pro" 下强制要求高强度 JWT 密钥、15 分钟空闲超时与分布式 Redis 会话存储。
func TestValidateConfigProMode(t *testing.T) {
	var devCfg Config
	devCfg.Mode = "dev"
	if err := ValidateConfig(devCfg, "dev-portal-jwt-secret-change-in-production-32b"); err != nil {
		t.Fatalf("dev mode should skip pro guardrails, got: %v", err)
	}

	var proCfg Config
	proCfg.Mode = "pro"
	proCfg.Auth.IdleTimeoutSeconds = 900
	proCfg.Redis.Addrs = []string{"10.0.0.10:6379"}
	proCfg.Redis.Password = "Pr0d-P0rtal-R3dis!"

	if err := ValidateConfig(proCfg, "dev-portal-jwt-secret-change-in-production-32b"); err == nil {
		t.Fatalf("pro mode with default JWT secret must fail")
	}
	if err := ValidateConfig(proCfg, "short-secret"); err == nil {
		t.Fatalf("pro mode with <32B JWT secret must fail")
	}

	strongSecret := "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	proCfg.Auth.IdleTimeoutSeconds = 1800
	if err := ValidateConfig(proCfg, strongSecret); err == nil {
		t.Fatalf("pro mode with IdleTimeoutSeconds > 900 must fail")
	}

	proCfg.Auth.IdleTimeoutSeconds = 900
	proCfg.Redis.Addrs = nil
	if err := ValidateConfig(proCfg, strongSecret); err == nil {
		t.Fatalf("pro mode without Redis.Addrs must fail")
	}

	proCfg.Redis.Addrs = []string{"10.0.0.10:6379"}
	if err := ValidateConfig(proCfg, strongSecret); err != nil {
		t.Fatalf("valid pro config should pass, got: %v", err)
	}
}
