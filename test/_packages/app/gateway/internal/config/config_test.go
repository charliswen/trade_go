package config

import "testing"

// TestValidateConfigProMode 验证 gateway 在 Mode == "pro" 下强制要求开启鉴权与配置分布式 Redis 防重放。
func TestValidateConfigProMode(t *testing.T) {
	var devCfg Config
	devCfg.Mode = "dev"
	if err := ValidateConfig(devCfg); err != nil {
		t.Fatalf("dev mode should skip pro guardrails, got: %v", err)
	}

	var proCfg Config
	proCfg.Mode = "pro"
	if err := ValidateConfig(proCfg); err == nil {
		t.Fatalf("pro mode with Auth.Enabled=false must fail")
	}

	proCfg.Auth.Enabled = true
	if err := ValidateConfig(proCfg); err == nil {
		t.Fatalf("pro mode without Redis.Addrs must fail")
	}

	proCfg.Redis.Addrs = []string{"10.0.0.10:6379"}
	proCfg.Redis.Password = "change_me_redis"
	if err := ValidateConfig(proCfg); err == nil {
		t.Fatalf("pro mode with placeholder Redis.Password must fail")
	}

	proCfg.Redis.Password = "S3cur3-Pr0d-R3dis-K3y!"
	if err := ValidateConfig(proCfg); err != nil {
		t.Fatalf("valid pro config should pass, got: %v", err)
	}
}
