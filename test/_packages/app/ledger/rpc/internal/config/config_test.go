package config

import (
	"testing"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

// TestValidateConfigProModeFailFast 验证生产模式（Mode=pro）下的 PCI DSS 配置护栏，
// 确保开启公网节假日同步、开发占位库口令、未启用 MySQL/Redis TLS 均会被 Fail-Fast 拦截。
func TestValidateConfigProModeFailFast(t *testing.T) {
	validPro := func() Config {
		var c Config
		c.Mode = "pro"
		c.DB.DataSource = "ledger_app:S3cur3ProdP@ss!@tcp(10.0.0.10:3306)/trade_ledger?charset=utf8mb4&parseTime=true&loc=UTC&tls=true"
		c.Cache = cache.CacheConf{
			{
				RedisConf: redis.RedisConf{
					Host: "10.0.0.11:6379",
					Type: "node",
					Pass: "R3disProdS3cr3t!",
					Tls:  true,
				},
			},
		}
		c.HolidaySync.AllowOutbound = false
		return c
	}

	if err := ValidateConfig(validPro()); err != nil {
		t.Fatalf("valid pro config should pass, got: %v", err)
	}

	// 开发模式允许本地明文连接与占位密码，避免阻断本地联调
	var devCfg Config
	devCfg.Mode = "dev"
	devCfg.DB.DataSource = "root:change_me@tcp(127.0.0.1:3306)/trade_ledger"
	devCfg.HolidaySync.AllowOutbound = true
	if err := ValidateConfig(devCfg); err != nil {
		t.Fatalf("dev config should pass, got: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{
			name: "forbid_outbound_holiday_sync",
			mutate: func(c *Config) {
				c.HolidaySync.AllowOutbound = true
			},
		},
		{
			name: "forbid_placeholder_db_password",
			mutate: func(c *Config) {
				c.DB.DataSource = "root:change_me@tcp(10.0.0.10:3306)/trade_ledger?tls=true"
			},
		},
		{
			name: "require_db_tls",
			mutate: func(c *Config) {
				c.DB.DataSource = "ledger_app:S3cur3ProdP@ss!@tcp(10.0.0.10:3306)/trade_ledger?charset=utf8mb4"
			},
		},
		{
			name: "forbid_db_tls_skip_verify",
			mutate: func(c *Config) {
				c.DB.DataSource = "ledger_app:S3cur3ProdP@ss!@tcp(10.0.0.10:3306)/trade_ledger?tls=skip-verify"
			},
		},
		{
			name: "require_redis_tls",
			mutate: func(c *Config) {
				c.Cache[0].Tls = false
			},
		},
		{
			name: "require_redis_non_placeholder_pass",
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
