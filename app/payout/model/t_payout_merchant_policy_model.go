package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutMerchantPolicyModel = (*customTPayoutMerchantPolicyModel)(nil)

type (
	// TPayoutMerchantPolicyModel 封装 t_payout_merchant_policy 数据访问与缓存失效扩展方法。
	TPayoutMerchantPolicyModel interface {
		tPayoutMerchantPolicyModel
		// EvictCache 在代付风控策略变更后清理主键与 (merchant_id, app_id, currency) 索引缓存。
		EvictCache(ctx context.Context, id, merchantID, appID int64, currency string) error
	}

	customTPayoutMerchantPolicyModel struct {
		*defaultTPayoutMerchantPolicyModel
	}
)

// NewTPayoutMerchantPolicyModel 创建带缓存失效能力的 t_payout_merchant_policy 数据访问实例。
func NewTPayoutMerchantPolicyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutMerchantPolicyModel {
	return &customTPayoutMerchantPolicyModel{
		defaultTPayoutMerchantPolicyModel: newTPayoutMerchantPolicyModel(conn, c, opts...),
	}
}

// EvictCache 清理指定代付风控策略 ID 与 (merchant_id, app_id, currency) 对应的 Redis 行缓存。
func (m *customTPayoutMerchantPolicyModel) EvictCache(ctx context.Context, id, merchantID, appID int64, currency string) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayoutMerchantPolicyIdPrefix, id))
	}
	if merchantID > 0 {
		keys = append(keys, fmt.Sprintf("%s%v:%v:%v", cacheTPayoutMerchantPolicyMerchantIdAppIdCurrencyPrefix, merchantID, appID, currency))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
