package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinMerchantKeyModel = (*customTPayinMerchantKeyModel)(nil)

type (
	// TPayinMerchantKeyModel 封装 t_payin_merchant_key 数据访问与缓存失效扩展方法。
	TPayinMerchantKeyModel interface {
		tPayinMerchantKeyModel
		// EvictCache 在密钥创建或状态更新后清理主键与 key_no 二级索引缓存。
		EvictCache(ctx context.Context, id int64, keyNo string) error
	}

	customTPayinMerchantKeyModel struct {
		*defaultTPayinMerchantKeyModel
	}
)

// NewTPayinMerchantKeyModel 创建带缓存失效能力的 t_payin_merchant_key 数据访问实例。
func NewTPayinMerchantKeyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinMerchantKeyModel {
	return &customTPayinMerchantKeyModel{
		defaultTPayinMerchantKeyModel: newTPayinMerchantKeyModel(conn, c, opts...),
	}
}

// EvictCache 清理指定代收密钥 ID 与 key_no 对应的 Redis 行缓存。
func (m *customTPayinMerchantKeyModel) EvictCache(ctx context.Context, id int64, keyNo string) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayinMerchantKeyIdPrefix, id))
	}
	if keyNo != "" {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayinMerchantKeyKeyNoPrefix, keyNo))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
