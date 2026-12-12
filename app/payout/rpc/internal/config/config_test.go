package config

import (
	"testing"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

// TestValidateConfigProModeFailFast 验证 payout-rpc 生产模式（Mode=pro）下的 PCI DSS 配置护栏。
func TestValidateConfigProModeFailFast(t *testing.T) {
	validPro := func() Config {
		var c Config
		c.Mode = "pro"
		c.DB.DataSource = "payout_app:Str0ngP@ss!2026@tcp(10.0.0.20:3306)/trade_payout?charset=utf8mb4&parseTime=true&loc=UTC&tls=true"
		c.Cache = cache.CacheConf{
			{
				RedisConf: redis.RedisConf{
					Host: "10.0.0.21:6379",
					Type: "node",
					Pass: "R3disS3cr3t!2026",
					Tls:  true,
				},
			},
		}
		return c
	}

	if err := ValidateConfig(validPro()); err != nil {
		t.Fatalf("valid pro config should pass, got: %v", err)
	}

	var devCfg Config
	devCfg.Mode = "dev"
	devCfg.DB.DataSource = "root:change_me@tcp(127.0.0.1:3306)/trade_payout"
	if err := ValidateConfig(devCfg); err != nil {
		t.Fatalf("dev config should pass, got: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{
			name: "forbid_placeholder_db_password",
			mutate: func(c *Config) {
				c.DB.DataSource = "root:change_me@tcp(10.0.0.20:3306)/trade_payout?tls=true"
			},
		},
		{
			name: "require_db_tls",
			mutate: func(c *Config) {
				c.DB.DataSource = "payout_app:Str0ngP@ss!2026@tcp(10.0.0.20:3306)/trade_payout?charset=utf8mb4"
			},
		},
		{
			name: "forbid_db_tls_skip_verify",
			mutate: func(c *Config) {
				c.DB.DataSource = "payout_app:Str0ngP@ss!2026@tcp(10.0.0.20:3306)/trade_payout?tls=skip-verify"
			},
		},
		{
			name: "require_redis_tls",
			mutate: func(c *Config) {
				c.Cache[0].Tls = false
			},
		},
		{
			name: "require_redis_password",
			mutate: func(c *Config) {
				c.Cache[0].Pass = ""
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := validPro()
			tc.mutate(&c)
			if err := ValidateConfig(c); err == nil {
				t.Fatalf("expected ValidateConfig to fail for case %s, got nil", tc.name)
			}
		})
	}
}
