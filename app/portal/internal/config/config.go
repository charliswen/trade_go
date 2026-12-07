// Package config 定义商户门户服务（portal）的配置结构。
package config

import (
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

// AuthConf 定义商户门户 JWT 会话签发配置。
type AuthConf struct {
	JWTSecret       string `json:",default=dev-portal-jwt-secret-change-in-production-32b"` // HS256 签名密钥（至少 16 字节）
	TokenTTLSeconds int64  `json:",default=7200"`                                           // 访问令牌有效期（秒，默认 2 小时）
}

// Config 包含 HTTP 监听配置、会话认证配置以及商户门户依赖的 6 个下游业务 RPC 客户端配置。
type Config struct {
	rest.RestConf
	Auth        AuthConf           // 商户门户 JWT 认证配置
	MerchantRpc zrpc.RpcClientConf // 商户档案与子账号登录鉴权
	ChannelRpc  zrpc.RpcClientConf // 币种与支付方式字典
	LedgerRpc   zrpc.RpcClientConf // 商户余额、流水与提现申请
	PayinRpc    zrpc.RpcClientConf // 代收订单与退款自助查询
	PayoutRpc   zrpc.RpcClientConf // 代付订单与商户后台下单
	NotifyRpc   zrpc.RpcClientConf // 回调记录查看、自助补发与模拟回调
}
