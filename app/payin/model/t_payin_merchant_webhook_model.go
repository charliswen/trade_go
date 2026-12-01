package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinMerchantWebhookModel = (*customTPayinMerchantWebhookModel)(nil)

type (
	// TPayinMerchantWebhookModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayinMerchantWebhookModel.
	TPayinMerchantWebhookModel interface {
		tPayinMerchantWebhookModel
	}

	customTPayinMerchantWebhookModel struct {
		*defaultTPayinMerchantWebhookModel
	}
)

// NewTPayinMerchantWebhookModel returns a model for the database table.
func NewTPayinMerchantWebhookModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinMerchantWebhookModel {
	return &customTPayinMerchantWebhookModel{
		defaultTPayinMerchantWebhookModel: newTPayinMerchantWebhookModel(conn, c, opts...),
	}
}
