// Package config 定义商户 OpenAPI 网关服务（gateway）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config 包含 HTTP 监听配置以及商户、代收、代付三个下游 RPC 客户端配置。
type Config struct {
	rest.RestConf
	MerchantRpc zrpc.RpcClientConf // 商户配置与密钥校验 RPC
	PayinRpc    zrpc.RpcClientConf // 代收交易核心 RPC
	PayoutRpc   zrpc.RpcClientConf // 代付交易核心 RPC
}
