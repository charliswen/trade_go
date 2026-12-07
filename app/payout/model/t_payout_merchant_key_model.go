package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutMerchantKeyModel = (*customTPayoutMerchantKeyModel)(nil)

type (
	// TPayoutMerchantKeyModel 封装 t_payout_merchant_key 数据访问与缓存失效扩展方法。
	TPayoutMerchantKeyModel interface {
		tPayoutMerchantKeyModel
		// EvictCache 在密钥创建或状态更新后清理主键与 key_no 二级索引缓存。
		EvictCache(ctx context.Context, id int64, keyNo string) error
	}

	customTPayoutMerchantKeyModel struct {
		*defaultTPayoutMerchantKeyModel
	}
)

// NewTPayoutMerchantKeyModel 创建带缓存失效能力的 t_payout_merchant_key 数据访问实例。
func NewTPayoutMerchantKeyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutMerchantKeyModel {
	return &customTPayoutMerchantKeyModel{
		defaultTPayoutMerchantKeyModel: newTPayoutMerchantKeyModel(conn, c, opts...),
	}
}

// EvictCache 清理指定代付密钥 ID 与 key_no 对应的 Redis 行缓存。
func (m *customTPayoutMerchantKeyModel) EvictCache(ctx context.Context, id int64, keyNo string) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayoutMerchantKeyIdPrefix, id))
	}
	if keyNo != "" {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayoutMerchantKeyKeyNoPrefix, keyNo))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
