package config

import (
	"testing"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

// TestValidateConfigProMode 验证 payin-rpc 在 Mode == "pro" 下强制要求非占位 DB/Redis 口令与受验 TLS。
func TestValidateConfigProMode(t *testing.T) {
	var devCfg Config
	devCfg.Mode = "dev"
	if err := ValidateConfig(devCfg); err != nil {
		t.Fatalf("dev mode should skip pro guardrails, got: %v", err)
	}

	var proCfg Config
	proCfg.Mode = "pro"
	proCfg.DB.DataSource = "user:change_me@tcp(10.0.0.1:3306)/trade_payin?tls=true"
	if err := ValidateConfig(proCfg); err == nil {
		t.Fatalf("pro mode with placeholder DB password must fail")
	}

	proCfg.DB.DataSource = "user:Str0ngP@ss!@tcp(10.0.0.1:3306)/trade_payin?tls=skip-verify"
	if err := ValidateConfig(proCfg); err == nil {
		t.Fatalf("pro mode with tls=skip-verify must fail")
	}

	proCfg.DB.DataSource = "user:Str0ngP@ss!@tcp(10.0.0.1:3306)/trade_payin?tls=true"
	proCfg.Cache = cache.CacheConf{
		{RedisConf: redis.RedisConf{Host: "10.0.0.2:6379", Pass: "Str0ngR3dis!", Tls: false}},
	}
	if err := ValidateConfig(proCfg); err == nil {
		t.Fatalf("pro mode with Cache TLS disabled must fail")
	}

	proCfg.Cache = cache.CacheConf{
		{RedisConf: redis.RedisConf{Host: "10.0.0.2:6379", Pass: "change_me", Tls: true}},
	}
	if err := ValidateConfig(proCfg); err == nil {
		t.Fatalf("pro mode with placeholder Cache password must fail")
	}

	proCfg.Cache = cache.CacheConf{
		{RedisConf: redis.RedisConf{Host: "10.0.0.2:6379", Pass: "Str0ngR3dis!", Tls: true}},
	}
	if err := ValidateConfig(proCfg); err != nil {
		t.Fatalf("valid pro config should pass, got: %v", err)
	}
}
