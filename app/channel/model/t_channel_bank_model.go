package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelBankModel = (*customTChannelBankModel)(nil)

type (
	// TChannelBankModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelBankModel.
	TChannelBankModel interface {
		tChannelBankModel
	}

	customTChannelBankModel struct {
		*defaultTChannelBankModel
	}
)

// NewTChannelBankModel returns a model for the database table.
func NewTChannelBankModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelBankModel {
	return &customTChannelBankModel{
		defaultTChannelBankModel: newTChannelBankModel(conn, c, opts...),
	}
}
