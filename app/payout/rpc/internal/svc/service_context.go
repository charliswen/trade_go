// Package svc 组装 payout-rpc 所需的代付域全量数据库 Model、AEAD 密钥环以及跨服务 RPC 客户端。
package svc

import (
	"errors"
	"os"
	"strings"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"

	"trade_go/app/channel/rpc/channel"
	"trade_go/app/ledger/rpc/ledger"
	"trade_go/app/merchant/rpc/merchant"
	"trade_go/app/notify/rpc/notify"
	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/config"
	"trade_go/app/risk/rpc/risk"
	"trade_go/pkg/crypto"
	"trade_go/pkg/idgen"
)

// ServiceContext 保存 payout-rpc 全局共享依赖。
type ServiceContext struct {
	Config               config.Config
	DB                   sqlx.SqlConn
	IDGen                *idgen.Generator                  // 代付单号生成器（节点 ID=5）
	AEAD                 *crypto.VersionedAEAD             // 商户代付对称密钥 AEAD 加解密器
	OrderModel           model.TPayoutOrderModel           // 代付主订单 Model
	BatchModel           model.TPayoutBatchModel           // 批量代付批次 Model
	OrderLogModel        model.TPayoutOrderLogModel        // 代付状态机操作流水 Model
	ConfirmModel         model.TPayoutConfirmModel         // 大额/突发二次确认单 Model
	PartialRefundModel   model.TPayoutPartialRefundModel   // 代付部分成功退回任务 Model
	CreateFailModel      model.TPayoutCreateFailModel      // 代付下单失败排查 Model
	FeeRuleModel         model.TPayoutFeeRuleModel         // 商户代付收费规则 Model
	MerchantKeyModel     model.TPayoutMerchantKeyModel     // 代付商户密钥 Model（与代收物理隔离）
	MerchantIPModel      model.TPayoutMerchantIpModel      // 代付商户 IP 白名单 Model（与代收物理隔离）
	MerchantProductModel model.TPayoutMerchantProductModel // 商户代付产品开通与限额 Model
	MerchantPolicyModel  model.TPayoutMerchantPolicyModel  // 商户代付风控与扣款策略 Model
	MerchantWebhookModel model.TPayoutMerchantWebhookModel // 商户代付回调地址 Model
	MerchantRpc          merchant.Merchant                 // 商户域 RPC 客户端（可选）
	ChannelRpc           channel.Channel                   // 渠道域 RPC 客户端
	LedgerRpc            ledger.Ledger                     // 账务域 RPC 客户端
	NotifyRpc            notify.Notify                     // 商户通知域 RPC 客户端（可选）
	RiskRpc              risk.Risk                         // 风控域 RPC 客户端（可选）
}

// NewServiceContext 初始化 trade_payout 数据库连接、AEAD 密钥环与代付域全部依赖，并在生产模式启动前执行 PCI 配置强校验。
func NewServiceContext(c config.Config) *ServiceContext {
	if err := config.ValidateConfig(c); err != nil {
		panic(err)
	}
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewServiceGenerator(5, c.Mode)
	if err != nil {
		panic(err)
	}
	aead, err := buildPayoutAEAD(c.Mode, c.CredentialCrypto)
	if err != nil {
		panic(err)
	}

	svcCtx := &ServiceContext{
		Config:               c,
		DB:                   conn,
		IDGen:                gen,
		AEAD:                 aead,
		OrderModel:           model.NewTPayoutOrderModel(conn, c.Cache),
		BatchModel:           model.NewTPayoutBatchModel(conn, c.Cache),
		OrderLogModel:        model.NewTPayoutOrderLogModel(conn, c.Cache),
		ConfirmModel:         model.NewTPayoutConfirmModel(conn, c.Cache),
		PartialRefundModel:   model.NewTPayoutPartialRefundModel(conn, c.Cache),
		CreateFailModel:      model.NewTPayoutCreateFailModel(conn, c.Cache),
		FeeRuleModel:         model.NewTPayoutFeeRuleModel(conn, c.Cache),
		MerchantKeyModel:     model.NewTPayoutMerchantKeyModel(conn, c.Cache),
		MerchantIPModel:      model.NewTPayoutMerchantIpModel(conn, c.Cache),
		MerchantProductModel: model.NewTPayoutMerchantProductModel(conn, c.Cache),
		MerchantPolicyModel:  model.NewTPayoutMerchantPolicyModel(conn, c.Cache),
		MerchantWebhookModel: model.NewTPayoutMerchantWebhookModel(conn, c.Cache),
		ChannelRpc:           channel.NewChannel(zrpc.MustNewClient(c.ChannelRpc)),
		LedgerRpc:            ledger.NewLedger(zrpc.MustNewClient(c.LedgerRpc)),
	}
	if hasRPCTarget(c.MerchantRpc) {
		svcCtx.MerchantRpc = merchant.NewMerchant(zrpc.MustNewClient(c.MerchantRpc))
	}
	if hasRPCTarget(c.NotifyRpc) {
		svcCtx.NotifyRpc = notify.NewNotify(zrpc.MustNewClient(c.NotifyRpc))
	}
	if hasRPCTarget(c.RiskRpc) {
		svcCtx.RiskRpc = risk.NewRisk(zrpc.MustNewClient(c.RiskRpc))
	}
	return svcCtx
}

func hasRPCTarget(c zrpc.RpcClientConf) bool {
	return len(c.Endpoints) > 0 || strings.TrimSpace(c.Target) != "" || len(c.Etcd.Hosts) > 0
}

func buildPayoutAEAD(mode string, cfg config.CredentialCryptoConf) (*crypto.VersionedAEAD, error) {
	merged := make(map[string]string, len(cfg.Keys)+len(cfg.KeysHex))
	for k, v := range cfg.KeysHex {
		merged[k] = v
	}
	for k, v := range cfg.Keys {
		merged[k] = v
	}
	aead, err := crypto.NewVersionedAEADFromMap(cfg.CurrentVersion, merged, "PAYOUT_CRED_KEY_V1")
	if err != nil {
		return nil, err
	}
	if aead != nil {
		return aead, nil
	}
	fallback := strings.TrimSpace(os.Getenv("TRADE_PAYOUT_MASTER_KEY_HEX"))
	if fallback != "" {
		return crypto.NewVersionedAEADFromMap("v1", map[string]string{"v1": fallback}, "")
	}
	// 生产模式（pro）严禁使用源码内置开发密钥，缺配时直接 fail-fast 阻止启动
	if strings.EqualFold(strings.TrimSpace(mode), "pro") {
		return nil, errors.New("payout_rpc: CredentialCrypto.Keys or PAYOUT_CRED_KEY_V1 is required in pro mode")
	}
	return crypto.NewVersionedAEADFromMap("v1", map[string]string{"v1": "404142434445464748494a4b4c4d4e4f505152535455565758595a5b5c5d5e5f"}, "")
}
