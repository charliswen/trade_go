package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutMerchantWebhookModel = (*customTPayoutMerchantWebhookModel)(nil)

type (
	// TPayoutMerchantWebhookModel 封装 t_payout_merchant_webhook 数据访问与缓存失效扩展方法。
	TPayoutMerchantWebhookModel interface {
		tPayoutMerchantWebhookModel
		// EvictCache 在 Webhook 配置变更后清理主键与 (merchant_id, app_id) 索引缓存。
		EvictCache(ctx context.Context, id, merchantID, appID int64) error
	}

	customTPayoutMerchantWebhookModel struct {
		*defaultTPayoutMerchantWebhookModel
	}
)

// NewTPayoutMerchantWebhookModel 创建带缓存失效能力的 t_payout_merchant_webhook 数据访问实例。
func NewTPayoutMerchantWebhookModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutMerchantWebhookModel {
	return &customTPayoutMerchantWebhookModel{
		defaultTPayoutMerchantWebhookModel: newTPayoutMerchantWebhookModel(conn, c, opts...),
	}
}

// EvictCache 清理指定代付 Webhook 记录与 (merchant_id, app_id) 对应的 Redis 行缓存。
func (m *customTPayoutMerchantWebhookModel) EvictCache(ctx context.Context, id, merchantID, appID int64) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayoutMerchantWebhookIdPrefix, id))
	}
	if merchantID > 0 {
		keys = append(keys, fmt.Sprintf("%s%v:%v", cacheTPayoutMerchantWebhookMerchantIdAppIdPrefix, merchantID, appID))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
