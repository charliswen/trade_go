package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutMerchantIpModel = (*customTPayoutMerchantIpModel)(nil)

type (
	// TPayoutMerchantIpModel 封装 t_payout_merchant_ip 数据访问与缓存失效扩展方法。
	TPayoutMerchantIpModel interface {
		tPayoutMerchantIpModel
		// EvictCache 在 IP 白名单记录变更后清理主键与 (merchant_id, app_id, ip_addr) 索引缓存。
		EvictCache(ctx context.Context, id, merchantID, appID int64, ipAddr string) error
	}

	customTPayoutMerchantIpModel struct {
		*defaultTPayoutMerchantIpModel
	}
)

// NewTPayoutMerchantIpModel 创建带缓存失效能力的 t_payout_merchant_ip 数据访问实例。
func NewTPayoutMerchantIpModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutMerchantIpModel {
	return &customTPayoutMerchantIpModel{
		defaultTPayoutMerchantIpModel: newTPayoutMerchantIpModel(conn, c, opts...),
	}
}

// EvictCache 清理指定代付 API IP 记录与旧/新唯一索引对应的 Redis 行缓存。
func (m *customTPayoutMerchantIpModel) EvictCache(ctx context.Context, id, merchantID, appID int64, ipAddr string) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayoutMerchantIpIdPrefix, id))
	}
	if merchantID > 0 && ipAddr != "" {
		keys = append(keys, fmt.Sprintf("%s%v:%v:%v", cacheTPayoutMerchantIpMerchantIdAppIdIpAddrPrefix, merchantID, appID, ipAddr))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
