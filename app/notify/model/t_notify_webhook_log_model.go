package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TNotifyWebhookLogModel = (*customTNotifyWebhookLogModel)(nil)

type (
	// TNotifyWebhookLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTNotifyWebhookLogModel.
	TNotifyWebhookLogModel interface {
		tNotifyWebhookLogModel
	}

	customTNotifyWebhookLogModel struct {
		*defaultTNotifyWebhookLogModel
	}
)

// NewTNotifyWebhookLogModel returns a model for the database table.
func NewTNotifyWebhookLogModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TNotifyWebhookLogModel {
	return &customTNotifyWebhookLogModel{
		defaultTNotifyWebhookLogModel: newTNotifyWebhookLogModel(conn, c, opts...),
	}
}
