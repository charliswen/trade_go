package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelAccountModel = (*customTChannelAccountModel)(nil)

type (
	// TChannelAccountModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelAccountModel.
	TChannelAccountModel interface {
		tChannelAccountModel
	}

	customTChannelAccountModel struct {
		*defaultTChannelAccountModel
	}
)

// NewTChannelAccountModel returns a model for the database table.
func NewTChannelAccountModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelAccountModel {
	return &customTChannelAccountModel{
		defaultTChannelAccountModel: newTChannelAccountModel(conn, c, opts...),
	}
}
