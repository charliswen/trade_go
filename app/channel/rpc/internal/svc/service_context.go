// Package svc 组装 channel-rpc 所需的数据库连接、上游适配器注册表、二级热更新缓存与自动配置调度门面。
package svc

import (
	"context"
	"strings"
	"time"

	zredis "github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/adapter/impls"
	"trade_go/app/channel/governor"
	"trade_go/app/channel/model"
	"trade_go/app/channel/router"
	"trade_go/app/channel/rpc/internal/config"
	"trade_go/app/ops/rpc/ops"
	"trade_go/pkg/crypto"
	"trade_go/pkg/hotcache"
	"trade_go/pkg/idgen"
)

// ServiceContext 保存 channel-rpc 全局共享依赖。
type ServiceContext struct {
	Config                  config.Config
	DB                      sqlx.SqlConn
	AEAD                    *crypto.VersionedAEAD             // 通道敏感凭据版本化 AES-256-GCM 加解密器
	IDGen                   *idgen.Generator                  // 全局分布式 ID 生成器（用于 Outbox 事件 ID 等）
	Adapters                *adapter.Registry                 // 上游 PSP 适配器注册表
	Dispatcher              *adapter.Dispatcher               // 按自定义通道/账号编码自动加载配置（含 L1 热更缓存）并路由的统一调度门面
	CacheManager            *hotcache.Manager                 // 多副本热更新协调器（订阅 Redis Pub/Sub 毫秒级淘汰 L1）
	ConfigCache             *ChannelConfigCache               // 高频多行配置二级缓存（成本/产品/路由/错误码/银行/域名/策略/熔断/计划）
	CircuitBreaker          *governor.CircuitBreaker          // 通道滑动窗口自动熔断与半开探活器
	QuotaTracker            *governor.QuotaTracker            // 按通道时区切日/切月的日/月限额实时统计器
	DispatchState           *router.DispatchState             // 路由加权分流（SWRR）与顺序轮询内存状态器
	ChannelModel            model.TChannelModel               // 通道主表 Model
	AccountModel            model.TChannelAccountModel        // 通道子商户 MID Model
	ProductModel            model.TChannelProductModel        // 通道产品 Model
	PolicyModel             model.TMerchantChannelPolicyModel // 多主体通道产品策略 Model（商户/商户组/代理）
	OpsRpc                  ops.Ops                           // 平台运维配置域 RPC 客户端（解析五类默认兜底域名，可为空降级）
	CircuitRuleModel        model.TChannelCircuitRuleModel    // 通道自动熔断规则 Model
	ScheduleModel           model.TChannelScheduleModel       // 通道定时维护/营业窗口 Model
	RouteRuleModel          model.TRouteRuleModel             // 路由规则主表 Model
	RouteRuleTargetModel    model.TRouteRuleTargetModel       // 路由规则目标池 Model
	RoutePolicyModel        model.TRoutePolicyModel           // 路由策略模板主表 Model
	RoutePolicyBindingModel model.TRoutePolicyBindingModel    // 商户组-分币种路由模板绑定 Model
	ErrorMappingModel       model.TChannelErrorMappingModel   // 上游错误码标准化映射 Model
	BankModel               model.TChannelBankModel           // 平台/通道银行编码映射 Model
	CostRuleModel           model.TChannelCostRuleModel       // 通道成本与返佣规则 Model
	BalanceModel            model.TChannelBalanceModel        // 通道实时余额快照与低水位预警 Model
	ProxyPoolModel          model.TChannelProxyPoolModel      // 通道出口代理池 Model
	AuditLogModel           model.TChannelAuditLogModel       // 通道变更与熔断审计日志 Model
	CurrencyModel           model.TCurrencyModel              // 币种字典 Model
	MethodModel             model.TPaymentMethodModel         // 支付方式字典 Model
	CardBinModel            model.TCardBinModel               // 卡 BIN 字典 Model
	PayinLogModel           model.TChannelPayinLogModel       // 代收通道报文与耗时日志 Model
	PayoutLogModel          model.TChannelPayoutLogModel      // 代付通道报文与耗时日志 Model
	UserBindingModel        model.TChannelUserBindingModel    // 平台统一用户编号与上游通道用户/受益人编号绑定 Model
}

// NewServiceContext 初始化 trade_channel 数据库连接、凭据密钥环、适配器注册表、二级缓存热更新与调度门面。
func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DB.DataSource)
	reg := impls.MustNewRegistry()

	aead, err := buildVersionedAEAD(c.CredentialCrypto)
	if err != nil {
		panic(err)
	}
	if aead == nil && strings.EqualFold(strings.TrimSpace(c.Mode), "pro") {
		panic("channel_rpc: CredentialCrypto.Keys or CHANNEL_CRED_KEY_V1 is required in pro mode")
	}

	channelModel := model.NewTChannelModel(conn, c.Cache)
	accountModel := model.NewTChannelAccountModel(conn, c.Cache)
	dbLoader := NewDBCredentialLoader(channelModel, accountModel, reg, aead)

	accountTTL := time.Duration(c.HotCache.AccountTTLSeconds) * time.Second
	if accountTTL <= 0 {
		accountTTL = 30 * time.Second
	}
	ruleTTL := time.Duration(c.HotCache.RuleTTLSeconds) * time.Second
	if ruleTTL <= 0 {
		ruleTTL = 60 * time.Second
	}
	redisTTL := time.Duration(c.HotCache.RedisTTLSeconds) * time.Second
	if redisTTL <= 0 {
		redisTTL = 5 * time.Minute
	}

	// 初始化 L2 Redis 存储、分布式日/月限额计数存储与 Redis Pub/Sub 跨副本热更新广播器（复用 c.Cache 首个节点配置）
	var (
		l2Store       hotcache.L2Store
		quotaStore    governor.QuotaStore
		circuitStore  governor.CircuitStateStore
		dispatchStore router.DispatchCounterStore
		broadcaster   hotcache.Broadcaster
	)
	if len(c.Cache) > 0 && strings.TrimSpace(c.Cache[0].Host) != "" {
		node := c.Cache[0]
		if rds, rErr := zredis.NewRedis(node.RedisConf); rErr == nil {
			l2Store = hotcache.NewGoZeroRedisStore(rds)
			quotaStore = governor.NewRedisQuotaStore(rds)
			circuitStore = governor.NewRedisCircuitStateStore(rds)
			dispatchStore = router.NewRedisDispatchCounterStore(rds)
		}
		addrs := strings.Split(node.Host, ",")
		for i := range addrs {
			addrs[i] = strings.TrimSpace(addrs[i])
		}
		broadcaster = hotcache.NewRedisPubSubBroadcaster(addrs, node.Pass, c.HotCache.PubSubChannel)
	}

	var opsCli ops.Ops
	if len(c.OpsRpc.Endpoints) > 0 || strings.TrimSpace(c.OpsRpc.Target) != "" {
		if zcli, zErr := zrpc.NewClient(c.OpsRpc); zErr == nil {
			opsCli = ops.NewOps(zcli)
		}
	}

	cachedLoader := adapter.NewCachedCredentialLoader(dbLoader, accountTTL)
	cacheMgr := hotcache.NewManager(broadcaster)
	configCache := NewChannelConfigCache(conn, l2Store, cacheMgr, cachedLoader, opsCli, ruleTTL, redisTTL)
	dbLoader.SetConfigCache(configCache)

	cb := governor.NewCircuitBreaker(nil)
	if circuitStore != nil {
		cb.SetStateStore(circuitStore)
	}
	governor.RegisterCircuitStateListener(cacheMgr, cb)
	// 注册所有监听后再订阅，接收通道配置、域名池及人工熔断变更。
	cacheMgr.Start(context.Background())
	ds := router.NewDispatchState()
	if dispatchStore != nil {
		ds.SetCounterStore(dispatchStore)
	}

	gen, err := idgen.NewServiceGenerator(3, c.Mode)
	if err != nil {
		panic(err)
	}

	return &ServiceContext{
		Config:                  c,
		DB:                      conn,
		AEAD:                    aead,
		IDGen:                   gen,
		Adapters:                reg,
		Dispatcher:              adapter.NewDispatcher(reg, cachedLoader),
		CacheManager:            cacheMgr,
		ConfigCache:             configCache,
		CircuitBreaker:          cb,
		QuotaTracker:            governor.NewQuotaTracker(quotaStore, nil),
		DispatchState:           ds,
		ChannelModel:            channelModel,
		AccountModel:            accountModel,
		ProductModel:            model.NewTChannelProductModel(conn, c.Cache),
		PolicyModel:             model.NewTMerchantChannelPolicyModel(conn, c.Cache),
		OpsRpc:                  opsCli,
		CircuitRuleModel:        model.NewTChannelCircuitRuleModel(conn, c.Cache),
		ScheduleModel:           model.NewTChannelScheduleModel(conn, c.Cache),
		RouteRuleModel:          model.NewTRouteRuleModel(conn, c.Cache),
		RouteRuleTargetModel:    model.NewTRouteRuleTargetModel(conn, c.Cache),
		RoutePolicyModel:        model.NewTRoutePolicyModel(conn, c.Cache),
		RoutePolicyBindingModel: model.NewTRoutePolicyBindingModel(conn, c.Cache),
		ErrorMappingModel:       model.NewTChannelErrorMappingModel(conn, c.Cache),
		BankModel:               model.NewTChannelBankModel(conn, c.Cache),
		CostRuleModel:           model.NewTChannelCostRuleModel(conn, c.Cache),
		BalanceModel:            model.NewTChannelBalanceModel(conn, c.Cache),
		ProxyPoolModel:          model.NewTChannelProxyPoolModel(conn, c.Cache),
		AuditLogModel:           model.NewTChannelAuditLogModel(conn, c.Cache),
		CurrencyModel:           model.NewTCurrencyModel(conn, c.Cache),
		MethodModel:             model.NewTPaymentMethodModel(conn, c.Cache),
		CardBinModel:            model.NewTCardBinModel(conn, c.Cache),
		PayinLogModel:           model.NewTChannelPayinLogModel(conn, c.Cache),
		PayoutLogModel:          model.NewTChannelPayoutLogModel(conn, c.Cache),
		UserBindingModel:        model.NewTChannelUserBindingModel(conn, c.Cache),
	}
}

// Close 优雅关闭热更新 Pub/Sub 订阅协程及底层 Redis 连接。
func (s *ServiceContext) Close() {
	if s != nil && s.CacheManager != nil {
		s.CacheManager.Stop()
	}
}
