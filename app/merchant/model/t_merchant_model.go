package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantModel = (*customTMerchantModel)(nil)

type (
	// TMerchantModel 封装 t_merchant 主表数据访问与缓存失效扩展方法。
	TMerchantModel interface {
		tMerchantModel
		// EvictCache 在跨表事务（如状态 CAS 变更）提交后主动清理主键与商户号二级索引缓存，防止读到旧状态。
		EvictCache(ctx context.Context, id int64, merchantNo string) error
	}

	customTMerchantModel struct {
		*defaultTMerchantModel
	}
)

// NewTMerchantModel 创建带缓存失效能力的 t_merchant 数据访问实例。
func NewTMerchantModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantModel {
	return &customTMerchantModel{
		defaultTMerchantModel: newTMerchantModel(conn, c, opts...),
	}
}

// EvictCache 清理指定商户 ID 与商户号对应的 Redis 行缓存。
func (m *customTMerchantModel) EvictCache(ctx context.Context, id int64, merchantNo string) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantIdPrefix, id))
	}
	if merchantNo != "" {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantMerchantNoPrefix, merchantNo))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
