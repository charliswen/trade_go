package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TNotifyPayinLogModel = (*customTNotifyPayinLogModel)(nil)

type (
	// TNotifyPayinLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTNotifyPayinLogModel.
	TNotifyPayinLogModel interface {
		tNotifyPayinLogModel
	}

	customTNotifyPayinLogModel struct {
		*defaultTNotifyPayinLogModel
	}
)

// NewTNotifyPayinLogModel returns a model for the database table.
func NewTNotifyPayinLogModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TNotifyPayinLogModel {
	return &customTNotifyPayinLogModel{
		defaultTNotifyPayinLogModel: newTNotifyPayinLogModel(conn, c, opts...),
	}
}
