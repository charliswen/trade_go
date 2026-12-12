// Package config 定义商户 OpenAPI 网关服务（gateway）的配置结构与生产模式 PCI DSS 护栏。
package config

import (
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

// AuthConf 定义 OpenAPI 网关鉴权开关、接入环境、防重放时间窗、凭据短缓存与商户限流参数。
type AuthConf struct {
	Enabled               bool  `json:",default=false"` // 生产环境务必设为 true，开启代收/代付独立验签与 IP 白名单拦截
	Env                   int32 `json:",default=2"`     // 接入环境标识（1:Sandbox; 2:Production）
	MaxSkewSeconds        int64 `json:",default=300"`   // 允许客户端时间戳最大偏差（秒，默认 5 分钟）
	CredCacheTTLSeconds   int64 `json:",default=15"`    // 商户鉴权凭据本地短缓存 TTL（秒；<=0 禁用缓存）
	CredStaleGraceSeconds int64 `json:",default=60"`    // 下游 RPC 瞬断时陈旧凭据容灾宽限期（秒）
	RateLimitRPS          int64 `json:",default=200"`   // 单商户单业务域每秒放行速率（<=0 禁用限流）
	RateLimitBurst        int64 `json:",default=400"`   // 单商户单业务域令牌桶突发上限
}

// RedisConf 定义网关多实例共享的分布式防重放 Nonce Redis 连接配置。
type RedisConf struct {
	Addrs    []string `json:",optional"` // Redis 节点地址列表（为空时回退至单机内存防重放）
	Password string   `json:",optional"` // Redis 认证密码
	Tls      bool     `json:",optional"` // 使用 TLS 连接 Redis，校验节点证书
}

// Config 包含 HTTP 监听配置、OpenAPI 鉴权配置、可选 Redis 防重放配置以及商户/代收/代付下游 RPC 客户端配置。
type Config struct {
	rest.RestConf
	Auth        AuthConf           `json:",optional"` // OpenAPI 鉴权与防重放配置
	Redis       RedisConf          `json:",optional"` // 分布式 Nonce 防重放 Redis（多副本部署必填）
	MerchantRpc zrpc.RpcClientConf // 商户配置与准入校验 RPC
	PayinRpc    zrpc.RpcClientConf // 代收交易核心 RPC
	PayoutRpc   zrpc.RpcClientConf // 代付交易核心 RPC
}

// ValidateConfig 在生产模式（Mode == "pro"）下强校验 OpenAPI 网关安全基线（PCI DSS [P0-2]/[P0-3]）：
// 1. 严禁关闭 OpenAPI 鉴权开关（Auth.Enabled 必须为 true）；
// 2. 严禁退化至单机内存 Nonce 防重放（必须配置分布式 Redis 地址与非占位口令）。
func ValidateConfig(c Config) error {
	if !strings.EqualFold(strings.TrimSpace(c.Mode), "pro") {
		return nil
	}
	if !c.Auth.Enabled {
		return fmt.Errorf("gateway: Auth.Enabled must be true in pro mode (PCI DSS guardrail)")
	}
	hasRedisAddr := false
	for _, addr := range c.Redis.Addrs {
		if strings.TrimSpace(addr) != "" {
			hasRedisAddr = true
			break
		}
	}
	if !hasRedisAddr {
		return fmt.Errorf("gateway: Redis.Addrs is required in pro mode for distributed nonce replay protection")
	}
	lowerPass := strings.ToLower(strings.TrimSpace(c.Redis.Password))
	if lowerPass == "" || strings.Contains(lowerPass, "change_me") || strings.Contains(lowerPass, "change-me") || strings.Contains(lowerPass, "dev-only") {
		return fmt.Errorf("gateway: Redis.Password must be set to a non-placeholder secret in pro mode")
	}
	return nil
}
