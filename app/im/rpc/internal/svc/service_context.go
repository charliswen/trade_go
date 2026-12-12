// Package svc 组装 im-rpc 所需的机器人/群配置/模板/投递任务/指令审计 Model、AEAD 加解密与业务 RPC 客户端。
package svc

import (
	"encoding/hex"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"

	"trade_go/app/im/model"
	"trade_go/app/im/rpc/internal/config"
	"trade_go/app/ledger/rpc/ledger"
	"trade_go/app/payin/rpc/payin"
	"trade_go/app/payout/rpc/payout"
	"trade_go/pkg/crypto"
	"trade_go/pkg/httpx"
	"trade_go/pkg/idgen"
)

// ServiceContext 保存 im-rpc 全局共享依赖。
type ServiceContext struct {
	Config           config.Config
	DB               sqlx.SqlConn
	IDGen            *idgen.Generator         // IM 消息与指令单号生成器（节点 ID=8）
	AEAD             *crypto.VersionedAEAD    // 机器人 Token / Webhook 密钥加密器
	OutboundURLOpts  httpx.OutboundURLOptions // IM Webhook 出站 SSRF 与 HTTPS 校验策略
	HTTPClient       *http.Client             // IM Webhook 推送安全 HTTP 客户端（内置 Dial 级 SSRF 防护）
	BotModel         model.TImBotModel        // Telegram/Lark/Slack 机器人凭证 Model
	GroupModel       model.TImGroupModel      // 运营告警群/商户服务群配置 Model
	TemplateModel    model.TImTemplateModel   // 多语言消息与卡片模板 Model
	MessageTaskModel model.TImMessageTaskModel // 异步消息发送任务 Model
	CommandLogModel  model.TImCommandLogModel // 群指令与审批审计日志 Model
	LedgerRpc        ledger.Ledger
	PayinRpc         payin.Payin
	PayoutRpc        payout.Payout
}

// NewServiceContext 初始化 trade_im 数据库连接、AEAD 密钥环、SSRF 安全客户端与 IM 域依赖。
func NewServiceContext(c config.Config) *ServiceContext {
	isPro := strings.EqualFold(strings.TrimSpace(c.Mode), "pro")
	if isPro && c.AllowPrivateNetwork {
		panic("im_rpc: AllowPrivateNetwork is forbidden in pro mode")
	}
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewServiceGenerator(8, c.Mode)
	if err != nil {
		panic(err)
	}
	hexKey := strings.TrimSpace(os.Getenv("TRADE_IM_MASTER_KEY_HEX"))
	if hexKey == "" {
		if isPro {
			panic("im_rpc: TRADE_IM_MASTER_KEY_HEX is required in pro mode")
		}
		hexKey = "606162636465666768696a6b6c6d6e6f707172737475767778797a7b7c7d7e7f"
	}
	rawKey, err := hex.DecodeString(hexKey)
	if err != nil {
		panic(err)
	}
	aead, err := crypto.NewVersionedAEAD("v1", map[string][]byte{"v1": rawKey})
	if err != nil {
		panic(err)
	}
	urlOpts := httpx.OutboundURLOptionsForMode(c.Mode, c.AllowPrivateNetwork)

	svcCtx := &ServiceContext{
		Config:           c,
		DB:               conn,
		IDGen:            gen,
		AEAD:             aead,
		OutboundURLOpts:  urlOpts,
		HTTPClient:       httpx.NewSafeWebhookClient(6*time.Second, urlOpts),
		BotModel:         model.NewTImBotModel(conn, c.Cache),
		GroupModel:       model.NewTImGroupModel(conn, c.Cache),
		TemplateModel:    model.NewTImTemplateModel(conn, c.Cache),
		MessageTaskModel: model.NewTImMessageTaskModel(conn, c.Cache),
		CommandLogModel:  model.NewTImCommandLogModel(conn, c.Cache),
	}
	if hasTarget(c.LedgerRpc) {
		svcCtx.LedgerRpc = ledger.NewLedger(zrpc.MustNewClient(c.LedgerRpc))
	}
	if hasTarget(c.PayinRpc) {
		svcCtx.PayinRpc = payin.NewPayin(zrpc.MustNewClient(c.PayinRpc))
	}
	if hasTarget(c.PayoutRpc) {
		svcCtx.PayoutRpc = payout.NewPayout(zrpc.MustNewClient(c.PayoutRpc))
	}
	return svcCtx
}

func hasTarget(c zrpc.RpcClientConf) bool {
	return len(c.Endpoints) > 0 || strings.TrimSpace(c.Target) != "" || len(c.Etcd.Hosts) > 0
}
