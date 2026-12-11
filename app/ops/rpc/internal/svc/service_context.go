// Package svc 组装 ops-rpc 所需的数据库连接、敏感凭据加解密器、模型与热更新缓存。
package svc

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"

	zredis "github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"trade_go/app/ops/model"
	"trade_go/app/ops/rpc/internal/config"
	"trade_go/pkg/crypto"
	"trade_go/pkg/hotcache"
)

// ServiceContext 保存 ops-rpc 全局共享依赖。
type ServiceContext struct {
	Config        config.Config
	DB            sqlx.SqlConn
	AEAD          *crypto.VersionedAEAD    // SSL 私钥与敏感 KV 配置版本化 AES-256-GCM 加解密器
	CacheManager  *hotcache.Manager        // ops-rpc 跨副本热更新协调器
	OpsCache      *OpsConfigCache          // 域名池与全局配置二级缓存（支持联动广播 channel-rpc）
	DomainModel   model.TOpsDomainModel    // 平台五类域名池 Model
	ConfigModel   model.TOpsConfigModel    // 平台全局 KV 参数 Model
	AuditLogModel model.TOpsAuditLogModel  // 平台运维审计日志 Model
}

// NewServiceContext 初始化 trade_ops 数据库连接、密钥环、二级热更缓存与表 Model。
func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DB.DataSource)

	aead, err := buildVersionedAEAD(c.SecretCrypto)
	if err != nil {
		panic(err)
	}
	// PCI DSS 合规硬要求：生产模式必须配置主密钥，严禁明文降级或无密钥运行。
	if aead == nil && strings.EqualFold(strings.TrimSpace(c.Mode), "pro") {
		panic("ops_rpc: SecretCrypto.Keys or OPS_SECRET_KEY_V1 is required in pro mode")
	}

	l1TTL := time.Duration(c.HotCache.L1TTLSeconds) * time.Second
	if l1TTL <= 0 {
		l1TTL = 30 * time.Second
	}
	l2TTL := time.Duration(c.HotCache.L2TTLSeconds) * time.Second
	if l2TTL <= 0 {
		l2TTL = 5 * time.Minute
	}

	var (
		l2Store            hotcache.L2Store
		broadcaster        hotcache.Broadcaster
		channelBroadcaster hotcache.Broadcaster
	)
	if len(c.Cache) > 0 && strings.TrimSpace(c.Cache[0].Host) != "" {
		node := c.Cache[0]
		if rds, rErr := zredis.NewRedis(node.RedisConf); rErr == nil {
			l2Store = hotcache.NewGoZeroRedisStore(rds)
		}
		addrs := strings.Split(node.Host, ",")
		for i := range addrs {
			addrs[i] = strings.TrimSpace(addrs[i])
		}
		broadcaster = hotcache.NewRedisPubSubBroadcaster(addrs, node.Pass, c.HotCache.PubSubChannel)
		if chPub := strings.TrimSpace(c.HotCache.ChannelPubSubChannel); chPub != "" {
			channelBroadcaster = hotcache.NewRedisPubSubBroadcaster(addrs, node.Pass, chPub)
		}
	}

	cacheMgr := hotcache.NewManager(broadcaster)
	opsCache := NewOpsConfigCache(conn, l2Store, cacheMgr, channelBroadcaster, l1TTL, l2TTL)
	cacheMgr.Start(context.Background())

	return &ServiceContext{
		Config:        c,
		DB:            conn,
		AEAD:          aead,
		CacheManager:  cacheMgr,
		OpsCache:      opsCache,
		DomainModel:   model.NewTOpsDomainModel(conn, c.Cache),
		ConfigModel:   model.NewTOpsConfigModel(conn, c.Cache),
		AuditLogModel: model.NewTOpsAuditLogModel(conn, c.Cache),
	}
}

// Close 优雅停止后台 Redis Pub/Sub 订阅协程及广播连接。
func (s *ServiceContext) Close() {
	if s == nil {
		return
	}
	if s.CacheManager != nil {
		s.CacheManager.Stop()
	}
	if s.OpsCache != nil {
		s.OpsCache.Close()
	}
}

// buildVersionedAEAD 从服务配置或环境变量（OPS_SECRET_KEY_V1）初始化版本化 AES-256-GCM 密钥环。
func buildVersionedAEAD(conf config.SecretCryptoConf) (*crypto.VersionedAEAD, error) {
	keys := make(map[string][]byte, len(conf.Keys)+1)
	for ver, raw := range conf.Keys {
		k, err := decodeAES256Key(raw)
		if err != nil {
			return nil, fmt.Errorf("ops_rpc: invalid secret key %q: %w", ver, err)
		}
		keys[ver] = k
	}
	currentVer := strings.TrimSpace(conf.CurrentVersion)
	if len(keys) == 0 {
		if envKey := strings.TrimSpace(os.Getenv("OPS_SECRET_KEY_V1")); envKey != "" {
			k, err := decodeAES256Key(envKey)
			if err != nil {
				return nil, fmt.Errorf("ops_rpc: invalid OPS_SECRET_KEY_V1: %w", err)
			}
			keys["v1"] = k
			if currentVer == "" {
				currentVer = "v1"
			}
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}
	if currentVer == "" {
		for ver := range keys {
			currentVer = ver
			break
		}
	}
	return crypto.NewVersionedAEAD(currentVer, keys)
}

func decodeAES256Key(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if len(s) == 64 {
		if decoded, err := hex.DecodeString(s); err == nil && len(decoded) == 32 {
			return decoded, nil
		}
	}
	if len(s) == 32 {
		return []byte(s), nil
	}
	return nil, crypto.ErrInvalidKey
}
