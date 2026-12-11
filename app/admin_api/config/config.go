// Package config 定义 admin_api 服务的配置结构体，对应 etc/admin_api.yaml。
package config

import (
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config 包含 HTTP 监听配置、platform_admin 网关验签配置、内网回调客户端配置及 9 个下游 RPC 客户端配置。
type Config struct {
	rest.RestConf
	GatewayAuth      GatewayAuthConfig      // platform_admin 转发请求验签配置
	PlatformInternal PlatformInternalConfig // 调用 platform_admin 内部接口配置（审计/账号简介/权限同步）
	MerchantRpc      zrpc.RpcClientConf     // 商户域 RPC 客户端
	ChannelRpc       zrpc.RpcClientConf     // 渠道域 RPC 客户端
	LedgerRpc        zrpc.RpcClientConf     // 账务域 RPC 客户端
	PayinRpc         zrpc.RpcClientConf     // 代收域 RPC 客户端
	PayoutRpc        zrpc.RpcClientConf     // 代付域 RPC 客户端
	RiskRpc          zrpc.RpcClientConf     // 风控域 RPC 客户端
	NotifyRpc        zrpc.RpcClientConf     // 通知域 RPC 客户端
	ImRpc            zrpc.RpcClientConf     // IM 群机器人域 RPC 客户端
	AnalyticsRpc     zrpc.RpcClientConf     // 统计报表域 RPC 客户端
	OpsRpc           zrpc.RpcClientConf     // 平台运维与全局配置域 RPC 客户端
}

// GatewayAuthConfig 配置入站网关签名校验参数。
type GatewayAuthConfig struct {
	ExpectedBizDomain   string            `json:",default=acquiring"` // 期望的业务域（固定为 acquiring）
	MaxClockSkewSeconds int64             `json:",default=60"`        // 允许的最大时钟偏移秒数
	SigningKeys         map[string]string // 密钥版本 -> 共享 HMAC 密钥
}

// PlatformInternalConfig 配置 trade_go 主动回呼 platform_admin 内部接口的连接参数。
type PlatformInternalConfig struct {
	Enabled                bool   `json:",default=false"`     // 是否启用内部接口回调
	BaseURL                string `json:",optional"`          // platform_admin 内网基地址
	Caller                 string `json:",default=acquiring"` // 调用方业务域标识
	KeyVersion             string `json:",default=v1"`        // 内部签名密钥版本
	SigningKey             string `json:",optional"`          // 内部共享 HMAC 密钥
	TimeoutMs              int64  `json:",default=3000"`      // HTTP 超时（毫秒）
	AccountCacheTTLSeconds int64  `json:",default=300"`       // 管理员简介缓存过期时间（秒）
}
