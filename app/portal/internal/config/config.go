// Package config 定义商户门户服务（portal）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config 包含 HTTP 监听配置以及商户门户依赖的 6 个下游业务 RPC 客户端配置。
type Config struct {
	rest.RestConf
	MerchantRpc zrpc.RpcClientConf // 商户档案与子账号 RBAC
	ChannelRpc  zrpc.RpcClientConf // 币种与支付方式字典
	LedgerRpc   zrpc.RpcClientConf // 商户余额、流水与提现申请
	PayinRpc    zrpc.RpcClientConf // 代收订单与退款自助查询
	PayoutRpc   zrpc.RpcClientConf // 代付订单与批量代付上传
	NotifyRpc   zrpc.RpcClientConf // 回调记录查看与自助补发
}
