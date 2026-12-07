// Package svc 组装 payout-rpc 所需的代付订单/流水/二次确认 Model 以及渠道、账务、风控 RPC 客户端。
package svc

import (
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"

	"github.com/charliswen/trade_go/app/channel/rpc/channel"
	"github.com/charliswen/trade_go/app/ledger/rpc/ledger"
	"github.com/charliswen/trade_go/app/payout/model"
	"github.com/charliswen/trade_go/app/payout/rpc/internal/config"
	"github.com/charliswen/trade_go/app/risk/rpc/risk"
	"github.com/charliswen/trade_go/pkg/crypto"
	"github.com/charliswen/trade_go/pkg/idgen"
)

// ServiceContext 保存 payout-rpc 全局共享依赖。
type ServiceContext struct {
	Config               config.Config
	DB                   sqlx.SqlConn
	AEAD                 *crypto.VersionedAEAD         // 商户 HMAC 对称密钥版本化 AES-256-GCM 加解密器
	IDGen                *idgen.Generator              // 代付单号生成器（节点 ID=5）
	OrderModel           model.TPayoutOrderModel       // 代付主订单 Model
	OrderLogModel        model.TPayoutOrderLogModel    // 代付状态机操作流水 Model
	ConfirmModel         model.TPayoutConfirmModel     // 大额/突发代付人工二次确认单 Model
	MerchantKeyModel     model.TPayoutMerchantKeyModel // 代付商户 API 密钥 Model
	MerchantIPModel      model.TPayoutMerchantIpModel  // 代付 API IP 白名单 Model
	MerchantWebhookModel model.TPayoutMerchantWebhookModel
	MerchantProductModel model.TPayoutMerchantProductModel // 代付商户产品限额 Model
	FeeRuleModel         model.TPayoutFeeRuleModel         // 代付收费规则 Model
	MerchantPolicyModel  model.TPayoutMerchantPolicyModel  // 代付风控与二次确认策略 Model
	ChannelRpc           channel.Channel                   // 渠道域 RPC 客户端
	LedgerRpc            ledger.Ledger                     // 账务域 RPC 客户端
	RiskRpc              risk.Risk                         // 风控域 RPC 客户端
}

// NewServiceContext 初始化 trade_payout 数据库连接与代付域依赖。
func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewGenerator(5)
	if err != nil {
		panic(err)
	}
	aead, err := crypto.NewVersionedAEADFromMap(c.CredentialCrypto.CurrentVersion, c.CredentialCrypto.Keys, "PAYOUT_CRED_KEY_V1")
	if err != nil {
		panic(err)
	}
	return &ServiceContext{
		Config:               c,
		DB:                   conn,
		AEAD:                 aead,
		IDGen:                gen,
		OrderModel:           model.NewTPayoutOrderModel(conn, c.Cache),
		OrderLogModel:        model.NewTPayoutOrderLogModel(conn, c.Cache),
		ConfirmModel:         model.NewTPayoutConfirmModel(conn, c.Cache),
		MerchantKeyModel:     model.NewTPayoutMerchantKeyModel(conn, c.Cache),
		MerchantIPModel:      model.NewTPayoutMerchantIpModel(conn, c.Cache),
		MerchantWebhookModel: model.NewTPayoutMerchantWebhookModel(conn, c.Cache),
		MerchantProductModel: model.NewTPayoutMerchantProductModel(conn, c.Cache),
		FeeRuleModel:         model.NewTPayoutFeeRuleModel(conn, c.Cache),
		MerchantPolicyModel:  model.NewTPayoutMerchantPolicyModel(conn, c.Cache),
		ChannelRpc:           channel.NewChannel(zrpc.MustNewClient(c.ChannelRpc)),
		LedgerRpc:            ledger.NewLedger(zrpc.MustNewClient(c.LedgerRpc)),
		RiskRpc:              risk.NewRisk(zrpc.MustNewClient(c.RiskRpc)),
	}
}
