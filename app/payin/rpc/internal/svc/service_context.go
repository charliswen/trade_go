// Package svc 组装 payin-rpc 所需的代收订单/日志/退款 Model 以及渠道和风控 RPC 客户端。
package svc

import (
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"

	"github.com/charliswen/trade_go/app/channel/rpc/channel"
	"github.com/charliswen/trade_go/app/payin/model"
	"github.com/charliswen/trade_go/app/payin/rpc/internal/config"
	"github.com/charliswen/trade_go/app/risk/rpc/risk"
	"github.com/charliswen/trade_go/pkg/crypto"
	"github.com/charliswen/trade_go/pkg/idgen"
)

// ServiceContext 保存 payin-rpc 全局共享依赖。
type ServiceContext struct {
	Config               config.Config
	DB                   sqlx.SqlConn
	AEAD                 *crypto.VersionedAEAD        // 商户 HMAC 对称密钥版本化 AES-256-GCM 加解密器
	IDGen                *idgen.Generator             // 代收单号生成器（节点 ID=4）
	OrderModel           model.TPayinOrderModel       // 代收主订单 Model
	OrderLogModel        model.TPayinOrderLogModel    // 代收状态机操作流水 Model
	RefundModel          model.TPayinRefundModel      // 代收退款单 Model
	MerchantKeyModel     model.TPayinMerchantKeyModel // 代收商户 API 密钥 Model
	MerchantIPModel      model.TPayinMerchantIpModel  // 代收 API IP 白名单 Model
	MerchantWebhookModel model.TPayinMerchantWebhookModel
	MerchantProductModel model.TPayinMerchantProductModel // 代收商户产品限额 Model
	FeeRuleModel         model.TPayinFeeRuleModel         // 代收与争议收费规则 Model
	ChannelRpc           channel.Channel                  // 渠道域 RPC 客户端
	RiskRpc              risk.Risk                        // 风控域 RPC 客户端
}

// NewServiceContext 初始化 trade_payin 数据库连接与代收域依赖。
func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewGenerator(4)
	if err != nil {
		panic(err)
	}
	aead, err := crypto.NewVersionedAEADFromMap(c.CredentialCrypto.CurrentVersion, c.CredentialCrypto.Keys, "PAYIN_CRED_KEY_V1")
	if err != nil {
		panic(err)
	}
	return &ServiceContext{
		Config:               c,
		DB:                   conn,
		AEAD:                 aead,
		IDGen:                gen,
		OrderModel:           model.NewTPayinOrderModel(conn, c.Cache),
		OrderLogModel:        model.NewTPayinOrderLogModel(conn, c.Cache),
		RefundModel:          model.NewTPayinRefundModel(conn, c.Cache),
		MerchantKeyModel:     model.NewTPayinMerchantKeyModel(conn, c.Cache),
		MerchantIPModel:      model.NewTPayinMerchantIpModel(conn, c.Cache),
		MerchantWebhookModel: model.NewTPayinMerchantWebhookModel(conn, c.Cache),
		MerchantProductModel: model.NewTPayinMerchantProductModel(conn, c.Cache),
		FeeRuleModel:         model.NewTPayinFeeRuleModel(conn, c.Cache),
		ChannelRpc:           channel.NewChannel(zrpc.MustNewClient(c.ChannelRpc)),
		RiskRpc:              risk.NewRisk(zrpc.MustNewClient(c.RiskRpc)),
	}
}
