// Package config 定义商户 OpenAPI 网关服务（gateway）的配置结构。
package config

import (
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
