package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutMerchantProductModel = (*customTPayoutMerchantProductModel)(nil)

type (
	// TPayoutMerchantProductModel 封装 t_payout_merchant_product 数据访问与缓存失效扩展方法。
	TPayoutMerchantProductModel interface {
		tPayoutMerchantProductModel
		// EvictCache 在代付产品配置更新后主动清理主键与五元组唯一索引缓存。
		EvictCache(ctx context.Context, id, merchantID, appID int64, methodCode, countryCode, currency string) error
	}

	customTPayoutMerchantProductModel struct {
		*defaultTPayoutMerchantProductModel
	}
)

// NewTPayoutMerchantProductModel 创建带缓存失效能力的 t_payout_merchant_product 数据访问实例。
func NewTPayoutMerchantProductModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutMerchantProductModel {
	return &customTPayoutMerchantProductModel{
		defaultTPayoutMerchantProductModel: newTPayoutMerchantProductModel(conn, c, opts...),
	}
}

// EvictCache 清理指定代付商户产品 ID 与 (merchant_id, app_id, method_code, country_code, currency) 索引缓存。
func (m *customTPayoutMerchantProductModel) EvictCache(ctx context.Context, id, merchantID, appID int64, methodCode, countryCode, currency string) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayoutMerchantProductIdPrefix, id))
	}
	if merchantID > 0 && methodCode != "" && currency != "" {
		keys = append(keys, fmt.Sprintf("%s%v:%v:%v:%v:%v", cacheTPayoutMerchantProductMerchantIdAppIdMethodCodeCountryCodeCurrencyPrefix, merchantID, appID, methodCode, countryCode, currency))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
