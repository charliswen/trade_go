package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelPayinLogModel = (*customTChannelPayinLogModel)(nil)

type (
	// TChannelPayinLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelPayinLogModel.
	TChannelPayinLogModel interface {
		tChannelPayinLogModel
	}

	customTChannelPayinLogModel struct {
		*defaultTChannelPayinLogModel
	}
)

// NewTChannelPayinLogModel returns a model for the database table.
func NewTChannelPayinLogModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelPayinLogModel {
	return &customTChannelPayinLogModel{
		defaultTChannelPayinLogModel: newTChannelPayinLogModel(conn, c, opts...),
	}
}
