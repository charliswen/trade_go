// Package svc 组装 payin-rpc 所需的代收域全量数据库 Model、密钥加解密器以及跨服务 RPC 客户端。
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
	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/config"
	"trade_go/app/risk/rpc/risk"
	"trade_go/pkg/crypto"
	"trade_go/pkg/idgen"
)

// ServiceContext 保存 payin-rpc 全局共享依赖。
type ServiceContext struct {
	Config               config.Config
	DB                   sqlx.SqlConn
	IDGen                *idgen.Generator                 // 代收单号生成器（节点 ID=4）
	AEAD                 *crypto.VersionedAEAD            // 商户代收对称密钥 AEAD 加解密器
	OrderModel           model.TPayinOrderModel           // 代收主订单 Model
	CardExtModel         model.TPayinCardExtModel         // 国际卡交易扩展表 Model（PCI 合规 6+4 / 3DS / 预授权状态）
	OrderLogModel        model.TPayinOrderLogModel        // 代收状态机操作流水 Model
	RefundModel          model.TPayinRefundModel          // 代收退款单 Model
	PreDisputeModel      model.TPayinPreDisputeModel      // 预拒付管理 Model
	DisputeModel         model.TPayinDisputeModel         // 正式拒付管理 Model
	CreateFailModel      model.TPayinCreateFailModel      // 代收下单失败排查 Model
	CaseTimelineModel    model.TPayinCaseTimelineModel    // 退款/拒付时间轴 Model
	FeeRuleModel         model.TPayinFeeRuleModel         // 商户代收及争议收费规则 Model
	MerchantKeyModel     model.TPayinMerchantKeyModel     // 代收商户密钥 Model（与代付物理隔离）
	MerchantIPModel      model.TPayinMerchantIpModel      // 代收商户 IP 白名单 Model（与代付物理隔离）
	MerchantProductModel model.TPayinMerchantProductModel // 商户代收产品开通与限额 Model
	MerchantWebhookModel model.TPayinMerchantWebhookModel // 商户代收回调配置 Model
	MerchantRpc          merchant.Merchant                // 商户域 RPC 客户端（可选）
	ChannelRpc           channel.Channel                  // 渠道域 RPC 客户端
	LedgerRpc            ledger.Ledger                    // 账务域 RPC 客户端（可选）
	NotifyRpc            notify.Notify                    // 商户通知域 RPC 客户端（可选）
	RiskRpc              risk.Risk                        // 风控域 RPC 客户端（可选）
}

// NewServiceContext 初始化 trade_payin 数据库连接、AEAD 密钥环与跨服务 RPC 依赖，并在生产模式启动前执行 PCI 配置强校验。
func NewServiceContext(c config.Config) *ServiceContext {
	if err := config.ValidateConfig(c); err != nil {
		panic(err)
	}
	conn := sqlx.NewMysql(c.DB.DataSource)
	gen, err := idgen.NewServiceGenerator(4, c.Mode)
	if err != nil {
		panic(err)
	}
	aead, err := buildPayinAEAD(c.Mode, c.CredentialCrypto)
	if err != nil {
		panic(err)
	}

	svcCtx := &ServiceContext{
		Config:               c,
		DB:                   conn,
		IDGen:                gen,
		AEAD:                 aead,
		OrderModel:           model.NewTPayinOrderModel(conn, c.Cache),
		CardExtModel:         model.NewTPayinCardExtModel(conn, c.Cache),
		OrderLogModel:        model.NewTPayinOrderLogModel(conn, c.Cache),
		RefundModel:          model.NewTPayinRefundModel(conn, c.Cache),
		PreDisputeModel:      model.NewTPayinPreDisputeModel(conn, c.Cache),
		DisputeModel:         model.NewTPayinDisputeModel(conn, c.Cache),
		CreateFailModel:      model.NewTPayinCreateFailModel(conn, c.Cache),
		CaseTimelineModel:    model.NewTPayinCaseTimelineModel(conn, c.Cache),
		FeeRuleModel:         model.NewTPayinFeeRuleModel(conn, c.Cache),
		MerchantKeyModel:     model.NewTPayinMerchantKeyModel(conn, c.Cache),
		MerchantIPModel:      model.NewTPayinMerchantIpModel(conn, c.Cache),
		MerchantProductModel: model.NewTPayinMerchantProductModel(conn, c.Cache),
		MerchantWebhookModel: model.NewTPayinMerchantWebhookModel(conn, c.Cache),
		ChannelRpc:           channel.NewChannel(zrpc.MustNewClient(c.ChannelRpc)),
	}
	if hasRPCTarget(c.MerchantRpc) {
		svcCtx.MerchantRpc = merchant.NewMerchant(zrpc.MustNewClient(c.MerchantRpc))
	}
	if hasRPCTarget(c.LedgerRpc) {
		svcCtx.LedgerRpc = ledger.NewLedger(zrpc.MustNewClient(c.LedgerRpc))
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

func buildPayinAEAD(mode string, cfg config.CredentialCryptoConf) (*crypto.VersionedAEAD, error) {
	merged := make(map[string]string, len(cfg.Keys)+len(cfg.KeysHex))
	for k, v := range cfg.KeysHex {
		merged[k] = v
	}
	for k, v := range cfg.Keys {
		merged[k] = v
	}
	aead, err := crypto.NewVersionedAEADFromMap(cfg.CurrentVersion, merged, "PAYIN_CRED_KEY_V1")
	if err != nil {
		return nil, err
	}
	if aead != nil {
		return aead, nil
	}
	fallback := strings.TrimSpace(os.Getenv("TRADE_PAYIN_MASTER_KEY_HEX"))
	if fallback != "" {
		return crypto.NewVersionedAEADFromMap("v1", map[string]string{"v1": fallback}, "")
	}
	// 生产模式（pro）严禁使用源码内置开发密钥，缺配时直接 fail-fast 阻止启动
	if strings.EqualFold(strings.TrimSpace(mode), "pro") {
		return nil, errors.New("payin_rpc: CredentialCrypto.Keys or PAYIN_CRED_KEY_V1 is required in pro mode")
	}
	return crypto.NewVersionedAEADFromMap("v1", map[string]string{"v1": "202122232425262728292a2b2c2d2e2f303132333435363738393a3b3c3d3e3f"}, "")
}
