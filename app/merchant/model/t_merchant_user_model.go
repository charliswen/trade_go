package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantUserModel = (*customTMerchantUserModel)(nil)

type (
	// TMerchantUserModel 封装 t_merchant_user 数据访问与缓存失效扩展方法。
	TMerchantUserModel interface {
		tMerchantUserModel
		// EvictCache 在子账号状态或安全凭证变更后主动清理主键与 (merchant_id, user_name) 联合索引缓存。
		EvictCache(ctx context.Context, id, merchantID int64, userName string) error
	}

	customTMerchantUserModel struct {
		*defaultTMerchantUserModel
	}
)

// NewTMerchantUserModel 创建带缓存失效能力的 t_merchant_user 数据访问实例。
func NewTMerchantUserModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantUserModel {
	return &customTMerchantUserModel{
		defaultTMerchantUserModel: newTMerchantUserModel(conn, c, opts...),
	}
}

// EvictCache 清理指定子账号 ID 与 (merchant_id, user_name) 对应的 Redis 行缓存。
func (m *customTMerchantUserModel) EvictCache(ctx context.Context, id, merchantID int64, userName string) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantUserIdPrefix, id))
	}
	if merchantID > 0 && userName != "" {
		keys = append(keys, fmt.Sprintf("%s%v:%v", cacheTMerchantUserMerchantIdUserNamePrefix, merchantID, userName))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
