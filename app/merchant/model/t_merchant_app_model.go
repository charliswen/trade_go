package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantAppModel = (*customTMerchantAppModel)(nil)

type (
	// TMerchantAppModel 封装 t_merchant_app 数据访问与缓存失效扩展方法。
	TMerchantAppModel interface {
		tMerchantAppModel
		// EvictCache 在应用配置更新后主动清理主键与 app_no 二级索引缓存。
		EvictCache(ctx context.Context, id int64, appNo string) error
	}

	customTMerchantAppModel struct {
		*defaultTMerchantAppModel
	}
)

// NewTMerchantAppModel 创建带缓存失效能力的 t_merchant_app 数据访问实例。
func NewTMerchantAppModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantAppModel {
	return &customTMerchantAppModel{
		defaultTMerchantAppModel: newTMerchantAppModel(conn, c, opts...),
	}
}

// EvictCache 清理指定应用 ID 与 app_no 对应的 Redis 行缓存。
func (m *customTMerchantAppModel) EvictCache(ctx context.Context, id int64, appNo string) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantAppIdPrefix, id))
	}
	if appNo != "" {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantAppAppNoPrefix, appNo))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
