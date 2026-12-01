package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelProductModel = (*customTChannelProductModel)(nil)

type (
	// TChannelProductModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelProductModel.
	TChannelProductModel interface {
		tChannelProductModel
	}

	customTChannelProductModel struct {
		*defaultTChannelProductModel
	}
)

// NewTChannelProductModel returns a model for the database table.
func NewTChannelProductModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelProductModel {
	return &customTChannelProductModel{
		defaultTChannelProductModel: newTChannelProductModel(conn, c, opts...),
	}
}
