package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TCardBinModel = (*customTCardBinModel)(nil)

type (
	// TCardBinModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTCardBinModel.
	TCardBinModel interface {
		tCardBinModel
	}

	customTCardBinModel struct {
		*defaultTCardBinModel
	}
)

// NewTCardBinModel returns a model for the database table.
func NewTCardBinModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TCardBinModel {
	return &customTCardBinModel{
		defaultTCardBinModel: newTCardBinModel(conn, c, opts...),
	}
}
