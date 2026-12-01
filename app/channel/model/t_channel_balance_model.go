package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelBalanceModel = (*customTChannelBalanceModel)(nil)

type (
	// TChannelBalanceModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelBalanceModel.
	TChannelBalanceModel interface {
		tChannelBalanceModel
	}

	customTChannelBalanceModel struct {
		*defaultTChannelBalanceModel
	}
)

// NewTChannelBalanceModel returns a model for the database table.
func NewTChannelBalanceModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelBalanceModel {
	return &customTChannelBalanceModel{
		defaultTChannelBalanceModel: newTChannelBalanceModel(conn, c, opts...),
	}
}
