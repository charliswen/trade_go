// Package svc 组装 notify-rpc 所需的代收域/代付域分离 Webhook 任务与投递日志 Model、授权模拟回调审计 Model 与 HTTP 投递器。
package svc

import (
	"crypto/rsa"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"

	"trade_go/app/notify/dispatcher"
	"trade_go/app/notify/model"
	"trade_go/app/notify/rpc/internal/config"
	"trade_go/app/payin/rpc/payin"
	"trade_go/app/payout/rpc/payout"
	"trade_go/pkg/crypto"
	"trade_go/pkg/httpx"
	"trade_go/pkg/idgen"
)

// ServiceContext 保存 notify-rpc 全局共享依赖。
type ServiceContext struct {
	Config             config.Config
	DB                 sqlx.SqlConn
	IDGen              *idgen.Generator             // 通知任务与模拟回调单号生成器（节点 ID=7）
	RSAPrivateKey      *rsa.PrivateKey              // 平台商户回调非对称 RSA2 回签私钥（pro 模式强制配置）
	PlatformKeyVersion string                       // 平台 RSA2 密钥版本号（写入 X-Key-Version）
	OutboundURLOpts    httpx.OutboundURLOptions     // 出站回调 URL SSRF 与 HTTPS 校验策略
	Dispatcher         *dispatcher.HTTPDispatcher   // 商户异步回调 HTTP 签名投递器
	AsyncSem           chan struct{}                // 异步首次投递并发信号量（防止慢商户耗尽协程）
	AsyncWG            sync.WaitGroup               // 优雅停机等待在途异步投递完成
	PayinTaskModel     model.TNotifyPayinTaskModel  // 代收域（代收/退款/预拒付/拒付）Webhook 任务 Model
	PayinLogModel      model.TNotifyPayinLogModel   // 代收域每次投递 HTTP 响应流水 Model
	PayoutTaskModel    model.TNotifyPayoutTaskModel // 代付域（代付）Webhook 任务 Model
	PayoutLogModel     model.TNotifyPayoutLogModel  // 代付域每次投递 HTTP 响应流水 Model
	MockLogModel       model.TNotifyMockLogModel    // 授权测试模拟回调审计日志 Model
	PayinRpc           payin.Payin                  // 可选：回写代收订单 notify_status
	PayoutRpc          payout.Payout                // 可选：回写代付订单 notify_status
}

// ValidateSecurityConfig 校验 notify-rpc 安全启动基线（pro 模式强制启用平台 RSA2 非对称回签并禁止放行内网地址）。
func ValidateSecurityConfig(c config.Config) (*rsa.PrivateKey, httpx.OutboundURLOptions, error) {
	isPro := strings.EqualFold(strings.TrimSpace(c.Mode), "pro")
	if isPro && c.Webhook.AllowPrivateNetwork {
		return nil, httpx.OutboundURLOptions{}, fmt.Errorf("notify_rpc: Webhook.AllowPrivateNetwork is forbidden in pro mode")
	}

	rawKey := strings.TrimSpace(c.Webhook.RSAPrivateKeyPEM)
	if rawKey == "" {
		rawKey = strings.TrimSpace(os.Getenv("TRADE_NOTIFY_RSA_PRIVATE_KEY_PEM"))
	}
	var rsaPriv *rsa.PrivateKey
	if rawKey != "" {
		parsed, err := crypto.ParseRSAPrivateKey(rawKey)
		if err != nil {
			return nil, httpx.OutboundURLOptions{}, fmt.Errorf("notify_rpc: parse Webhook RSA2 private key: %w", err)
		}
		rsaPriv = parsed
	} else if isPro {
		return nil, httpx.OutboundURLOptions{}, fmt.Errorf("notify_rpc: Webhook.RSAPrivateKeyPEM (or TRADE_NOTIFY_RSA_PRIVATE_KEY_PEM) is required in pro mode")
	}

	urlOpts := httpx.OutboundURLOptionsForMode(c.Mode, c.Webhook.AllowPrivateNetwork)
	return rsaPriv, urlOpts, nil
}

// NewServiceContext 初始化 trade_notify 数据库连接、平台 RSA2 回签密钥、SSRF 安全 HTTP 投递器与通知域依赖。
func NewServiceContext(c config.Config) *ServiceContext {
	rsaPriv, urlOpts, err := ValidateSecurityConfig(c)
	if err != nil {
		panic(err)
	}
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewServiceGenerator(7, c.Mode)
	if err != nil {
		panic(err)
	}
	timeout := time.Duration(c.Webhook.HTTPTimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	keyVer := strings.TrimSpace(c.Webhook.PlatformKeyVersion)
	if keyVer == "" {
		keyVer = "v1"
	}
	asyncConc := c.Webhook.AsyncConcurrency
	if asyncConc <= 0 {
		asyncConc = 32
	}
	var payinCli payin.Payin
	if len(c.PayinRpc.Endpoints) > 0 || strings.TrimSpace(c.PayinRpc.Target) != "" || c.PayinRpc.Etcd.Key != "" {
		payinCli = payin.NewPayin(zrpc.MustNewClient(c.PayinRpc))
	}
	var payoutCli payout.Payout
	if len(c.PayoutRpc.Endpoints) > 0 || strings.TrimSpace(c.PayoutRpc.Target) != "" || c.PayoutRpc.Etcd.Key != "" {
		payoutCli = payout.NewPayout(zrpc.MustNewClient(c.PayoutRpc))
	}
	return &ServiceContext{
		Config:             c,
		DB:                 conn,
		IDGen:              gen,
		RSAPrivateKey:      rsaPriv,
		PlatformKeyVersion: keyVer,
		OutboundURLOpts:    urlOpts,
		Dispatcher:         dispatcher.NewHTTPDispatcherWithOptions(timeout, urlOpts),
		AsyncSem:           make(chan struct{}, asyncConc),
		PayinTaskModel:     model.NewTNotifyPayinTaskModel(conn, c.Cache),
		PayinLogModel:      model.NewTNotifyPayinLogModel(conn, c.Cache),
		PayoutTaskModel:    model.NewTNotifyPayoutTaskModel(conn, c.Cache),
		PayoutLogModel:     model.NewTNotifyPayoutLogModel(conn, c.Cache),
		MockLogModel:       model.NewTNotifyMockLogModel(conn, c.Cache),
		PayinRpc:           payinCli,
		PayoutRpc:          payoutCli,
	}
}
