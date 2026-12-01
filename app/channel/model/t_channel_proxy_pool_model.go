package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelProxyPoolModel = (*customTChannelProxyPoolModel)(nil)

type (
	// TChannelProxyPoolModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelProxyPoolModel.
	TChannelProxyPoolModel interface {
		tChannelProxyPoolModel
	}

	customTChannelProxyPoolModel struct {
		*defaultTChannelProxyPoolModel
	}
)

// NewTChannelProxyPoolModel returns a model for the database table.
func NewTChannelProxyPoolModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelProxyPoolModel {
	return &customTChannelProxyPoolModel{
		defaultTChannelProxyPoolModel: newTChannelProxyPoolModel(conn, c, opts...),
	}
}
