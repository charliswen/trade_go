package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinMerchantIpModel = (*customTPayinMerchantIpModel)(nil)

type (
	// TPayinMerchantIpModel 封装 t_payin_merchant_ip 数据访问与缓存失效扩展方法。
	TPayinMerchantIpModel interface {
		tPayinMerchantIpModel
		// EvictCache 在 IP 白名单记录变更后清理主键与 (merchant_id, app_id, ip_addr) 索引缓存。
		EvictCache(ctx context.Context, id, merchantID, appID int64, ipAddr string) error
	}

	customTPayinMerchantIpModel struct {
		*defaultTPayinMerchantIpModel
	}
)

// NewTPayinMerchantIpModel 创建带缓存失效能力的 t_payin_merchant_ip 数据访问实例。
func NewTPayinMerchantIpModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinMerchantIpModel {
	return &customTPayinMerchantIpModel{
		defaultTPayinMerchantIpModel: newTPayinMerchantIpModel(conn, c, opts...),
	}
}

// EvictCache 清理指定代收 API IP 记录与旧/新唯一索引对应的 Redis 行缓存。
func (m *customTPayinMerchantIpModel) EvictCache(ctx context.Context, id, merchantID, appID int64, ipAddr string) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayinMerchantIpIdPrefix, id))
	}
	if merchantID > 0 && ipAddr != "" {
		keys = append(keys, fmt.Sprintf("%s%v:%v:%v", cacheTPayinMerchantIpMerchantIdAppIdIpAddrPrefix, merchantID, appID, ipAddr))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
