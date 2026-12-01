package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TNotifyMockLogModel = (*customTNotifyMockLogModel)(nil)

type (
	// TNotifyMockLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTNotifyMockLogModel.
	TNotifyMockLogModel interface {
		tNotifyMockLogModel
	}

	customTNotifyMockLogModel struct {
		*defaultTNotifyMockLogModel
	}
)

// NewTNotifyMockLogModel returns a model for the database table.
func NewTNotifyMockLogModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TNotifyMockLogModel {
	return &customTNotifyMockLogModel{
		defaultTNotifyMockLogModel: newTNotifyMockLogModel(conn, c, opts...),
	}
}
