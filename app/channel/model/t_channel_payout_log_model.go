package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelPayoutLogModel = (*customTChannelPayoutLogModel)(nil)

type (
	// TChannelPayoutLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelPayoutLogModel.
	TChannelPayoutLogModel interface {
		tChannelPayoutLogModel
	}

	customTChannelPayoutLogModel struct {
		*defaultTChannelPayoutLogModel
	}
)

// NewTChannelPayoutLogModel returns a model for the database table.
func NewTChannelPayoutLogModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelPayoutLogModel {
	return &customTChannelPayoutLogModel{
		defaultTChannelPayoutLogModel: newTChannelPayoutLogModel(conn, c, opts...),
	}
}
