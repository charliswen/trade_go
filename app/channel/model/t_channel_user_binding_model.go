package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelUserBindingModel = (*customTChannelUserBindingModel)(nil)

type (
	// TChannelUserBindingModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelUserBindingModel.
	TChannelUserBindingModel interface {
		tChannelUserBindingModel
	}

	customTChannelUserBindingModel struct {
		*defaultTChannelUserBindingModel
	}
)

// NewTChannelUserBindingModel returns a model for the database table.
func NewTChannelUserBindingModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelUserBindingModel {
	return &customTChannelUserBindingModel{
		defaultTChannelUserBindingModel: newTChannelUserBindingModel(conn, c, opts...),
	}
}
