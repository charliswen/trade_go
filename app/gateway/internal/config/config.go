// Package config 定义商户 OpenAPI 网关服务（gateway）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

// AuthConf 定义 OpenAPI 网关鉴权开关与防重放时间窗参数。
type AuthConf struct {
	Enabled        bool  `json:",default=false"` // 生产环境务必设为 true，开启代收/代付独立验签与 IP 白名单拦截
	MaxSkewSeconds int64 `json:",default=300"`   // 允许客户端时间戳最大偏差（秒，默认 5 分钟）
}

// Config 包含 HTTP 监听配置、OpenAPI 鉴权配置以及商户、代收、代付三个下游 RPC 客户端配置。
type Config struct {
	rest.RestConf
	Auth        AuthConf           `json:",optional"` // OpenAPI 鉴权与防重放配置
	MerchantRpc zrpc.RpcClientConf                    // 商户配置与准入校验 RPC
	PayinRpc    zrpc.RpcClientConf                    // 代收交易核心 RPC
	PayoutRpc   zrpc.RpcClientConf                    // 代付交易核心 RPC
}
