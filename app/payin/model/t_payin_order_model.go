package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinOrderModel = (*customTPayinOrderModel)(nil)

type (
	// TPayinOrderModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayinOrderModel.
	TPayinOrderModel interface {
		tPayinOrderModel
	}

	customTPayinOrderModel struct {
		*defaultTPayinOrderModel
	}
)

// NewTPayinOrderModel returns a model for the database table.
func NewTPayinOrderModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinOrderModel {
	return &customTPayinOrderModel{
		defaultTPayinOrderModel: newTPayinOrderModel(conn, c, opts...),
	}
}
