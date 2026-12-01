package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TNotifyWebhookTaskModel = (*customTNotifyWebhookTaskModel)(nil)

type (
	// TNotifyWebhookTaskModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTNotifyWebhookTaskModel.
	TNotifyWebhookTaskModel interface {
		tNotifyWebhookTaskModel
	}

	customTNotifyWebhookTaskModel struct {
		*defaultTNotifyWebhookTaskModel
	}
)

// NewTNotifyWebhookTaskModel returns a model for the database table.
func NewTNotifyWebhookTaskModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TNotifyWebhookTaskModel {
	return &customTNotifyWebhookTaskModel{
		defaultTNotifyWebhookTaskModel: newTNotifyWebhookTaskModel(conn, c, opts...),
	}
}
