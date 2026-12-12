// Package config 定义商户门户服务（portal）的配置结构与生产模式 PCI Req 8 护栏。
package config

import (
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

// AuthConf 定义商户门户 JWT 会话签发与空闲超时配置。
type AuthConf struct {
	JWTSecret          string `json:",default=dev-portal-jwt-secret-change-in-production-32b"` // HS256 签名密钥（生产至少 32 字节）
	TokenTTLSeconds    int64  `json:",default=7200"`                                           // 访问令牌绝对有效期（秒，默认 2 小时）
	IdleTimeoutSeconds int64  `json:",default=900"`                                            // PCI Req 8.2.8：空闲超时（秒，默认 15 分钟）
}

// RedisConf 定义多副本共享的门户会话空闲超时与吊销黑名单 Redis 配置。
type RedisConf struct {
	Addrs    []string `json:",optional"` // Redis 节点地址列表（生产模式必填）
	Password string   `json:",optional"` // Redis 认证密码
}

// Config 包含 HTTP 监听配置、会话认证配置以及商户门户依赖的 6 个下游业务 RPC 客户端配置。
type Config struct {
	rest.RestConf
	Auth        AuthConf           // 商户门户 JWT 认证配置
	Redis       RedisConf          `json:",optional"` // 可选：分布式会话吊销与空闲超时 Redis
	MerchantRpc zrpc.RpcClientConf // 商户档案与子账号登录鉴权
	ChannelRpc  zrpc.RpcClientConf // 币种与支付方式字典
	LedgerRpc   zrpc.RpcClientConf // 商户余额、流水与提现申请
	PayinRpc    zrpc.RpcClientConf // 代收订单与退款自助查询
	PayoutRpc   zrpc.RpcClientConf // 代付订单与商户后台下单
	NotifyRpc   zrpc.RpcClientConf // 回调记录查看、自助补发与模拟回调
}

// ValidateConfig 在生产模式（Mode == "pro"）下强校验商户门户 PCI Req 8 会话安全基线：
// 1. JWT 密钥至少 32 字节且不得使用默认/开发占位串；
// 2. 会话空闲超时不得超过 900 秒（15 分钟）；
// 3. 必须配置分布式 Redis 以保障多副本改密/冻结/登出秒级吊销生效。
func ValidateConfig(c Config, effectiveSecret string) error {
	if !strings.EqualFold(strings.TrimSpace(c.Mode), "pro") {
		return nil
	}
	s := strings.TrimSpace(effectiveSecret)
	lower := strings.ToLower(s)
	if len(s) < 32 || strings.Contains(lower, "dev-portal") || strings.Contains(lower, "change-in-production") || strings.Contains(lower, "change_me") || strings.Contains(lower, "dev-only") {
		return fmt.Errorf("portal: Auth.JWTSecret/PORTAL_JWT_SECRET must be a non-default >=32B secret in pro mode")
	}
	if c.Auth.IdleTimeoutSeconds <= 0 || c.Auth.IdleTimeoutSeconds > 900 {
		return fmt.Errorf("portal: Auth.IdleTimeoutSeconds must be in (0, 900] in pro mode (PCI DSS Req 8.2.8)")
	}
	hasRedis := false
	for _, a := range c.Redis.Addrs {
		if strings.TrimSpace(a) != "" {
			hasRedis = true
			break
		}
	}
	if !hasRedis {
		return fmt.Errorf("portal: Redis.Addrs is required in pro mode for distributed session idle-timeout and revocation")
	}
	lowerPass := strings.ToLower(strings.TrimSpace(c.Redis.Password))
	if lowerPass == "" || strings.Contains(lowerPass, "change_me") || strings.Contains(lowerPass, "change-me") || strings.Contains(lowerPass, "dev-only") {
		return fmt.Errorf("portal: Redis.Password must be set to a non-placeholder secret in pro mode")
	}
	return nil
}
