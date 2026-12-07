package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinMerchantProductModel = (*customTPayinMerchantProductModel)(nil)

type (
	// TPayinMerchantProductModel 封装 t_payin_merchant_product 数据访问与缓存失效扩展方法。
	TPayinMerchantProductModel interface {
		tPayinMerchantProductModel
		// EvictCache 在代收产品配置更新后主动清理主键与五元组唯一索引缓存。
		EvictCache(ctx context.Context, id, merchantID, appID int64, methodCode, countryCode, currency string) error
	}

	customTPayinMerchantProductModel struct {
		*defaultTPayinMerchantProductModel
	}
)

// NewTPayinMerchantProductModel 创建带缓存失效能力的 t_payin_merchant_product 数据访问实例。
func NewTPayinMerchantProductModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinMerchantProductModel {
	return &customTPayinMerchantProductModel{
		defaultTPayinMerchantProductModel: newTPayinMerchantProductModel(conn, c, opts...),
	}
}

// EvictCache 清理指定代收商户产品 ID 与 (merchant_id, app_id, method_code, country_code, currency) 索引缓存。
func (m *customTPayinMerchantProductModel) EvictCache(ctx context.Context, id, merchantID, appID int64, methodCode, countryCode, currency string) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayinMerchantProductIdPrefix, id))
	}
	if merchantID > 0 && methodCode != "" && currency != "" {
		keys = append(keys, fmt.Sprintf("%s%v:%v:%v:%v:%v", cacheTPayinMerchantProductMerchantIdAppIdMethodCodeCountryCodeCurrencyPrefix, merchantID, appID, methodCode, countryCode, currency))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
