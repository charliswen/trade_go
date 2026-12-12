package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TNotifyPayoutLogModel = (*customTNotifyPayoutLogModel)(nil)

type (
	// TNotifyPayoutLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTNotifyPayoutLogModel.
	TNotifyPayoutLogModel interface {
		tNotifyPayoutLogModel
	}

	customTNotifyPayoutLogModel struct {
		*defaultTNotifyPayoutLogModel
	}
)

// NewTNotifyPayoutLogModel returns a model for the database table.
func NewTNotifyPayoutLogModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TNotifyPayoutLogModel {
	return &customTNotifyPayoutLogModel{
		defaultTNotifyPayoutLogModel: newTNotifyPayoutLogModel(conn, c, opts...),
	}
}
