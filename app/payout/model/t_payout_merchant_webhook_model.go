package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutMerchantWebhookModel = (*customTPayoutMerchantWebhookModel)(nil)

type (
	// TPayoutMerchantWebhookModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayoutMerchantWebhookModel.
	TPayoutMerchantWebhookModel interface {
		tPayoutMerchantWebhookModel
	}

	customTPayoutMerchantWebhookModel struct {
		*defaultTPayoutMerchantWebhookModel
	}
)

// NewTPayoutMerchantWebhookModel returns a model for the database table.
func NewTPayoutMerchantWebhookModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutMerchantWebhookModel {
	return &customTPayoutMerchantWebhookModel{
		defaultTPayoutMerchantWebhookModel: newTPayoutMerchantWebhookModel(conn, c, opts...),
	}
}
