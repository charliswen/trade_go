package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelDomainPoolModel = (*customTChannelDomainPoolModel)(nil)

type (
	// TChannelDomainPoolModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelDomainPoolModel.
	TChannelDomainPoolModel interface {
		tChannelDomainPoolModel
	}

	customTChannelDomainPoolModel struct {
		*defaultTChannelDomainPoolModel
	}
)

// NewTChannelDomainPoolModel returns a model for the database table.
func NewTChannelDomainPoolModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelDomainPoolModel {
	return &customTChannelDomainPoolModel{
		defaultTChannelDomainPoolModel: newTChannelDomainPoolModel(conn, c, opts...),
	}
}
