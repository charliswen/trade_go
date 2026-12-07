package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantGroupModel = (*customTMerchantGroupModel)(nil)

type (
	// TMerchantGroupModel 封装 t_merchant_group 数据访问与缓存失效扩展方法。
	TMerchantGroupModel interface {
		tMerchantGroupModel
		// EvictCache 在直连更新分组后主动清理主键与分组编码二级索引缓存。
		EvictCache(ctx context.Context, id int64, groupCode string) error
	}

	customTMerchantGroupModel struct {
		*defaultTMerchantGroupModel
	}
)

// NewTMerchantGroupModel 创建带缓存失效能力的 t_merchant_group 数据访问实例。
func NewTMerchantGroupModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantGroupModel {
	return &customTMerchantGroupModel{
		defaultTMerchantGroupModel: newTMerchantGroupModel(conn, c, opts...),
	}
}

// EvictCache 清理指定分组 ID 与分组编码对应的 Redis 行缓存。
func (m *customTMerchantGroupModel) EvictCache(ctx context.Context, id int64, groupCode string) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantGroupIdPrefix, id))
	}
	if groupCode != "" {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantGroupGroupCodePrefix, groupCode))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
