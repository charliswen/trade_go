package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TFxRateModel = (*customTFxRateModel)(nil)

type (
	// TFxRateModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTFxRateModel.
	TFxRateModel interface {
		tFxRateModel
	}

	customTFxRateModel struct {
		*defaultTFxRateModel
	}
)

// NewTFxRateModel returns a model for the database table.
func NewTFxRateModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TFxRateModel {
	return &customTFxRateModel{
		defaultTFxRateModel: newTFxRateModel(conn, c, opts...),
	}
}
