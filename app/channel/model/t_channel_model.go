package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelModel = (*customTChannelModel)(nil)

type (
	// TChannelModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelModel.
	TChannelModel interface {
		tChannelModel
	}

	customTChannelModel struct {
		*defaultTChannelModel
	}
)

// NewTChannelModel returns a model for the database table.
func NewTChannelModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelModel {
	return &customTChannelModel{
		defaultTChannelModel: newTChannelModel(conn, c, opts...),
	}
}
