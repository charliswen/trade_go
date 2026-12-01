package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TCurrencyModel = (*customTCurrencyModel)(nil)

type (
	// TCurrencyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTCurrencyModel.
	TCurrencyModel interface {
		tCurrencyModel
	}

	customTCurrencyModel struct {
		*defaultTCurrencyModel
	}
)

// NewTCurrencyModel returns a model for the database table.
func NewTCurrencyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TCurrencyModel {
	return &customTCurrencyModel{
		defaultTCurrencyModel: newTCurrencyModel(conn, c, opts...),
	}
}
