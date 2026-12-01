package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinCardExtModel = (*customTPayinCardExtModel)(nil)

type (
	// TPayinCardExtModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayinCardExtModel.
	TPayinCardExtModel interface {
		tPayinCardExtModel
	}

	customTPayinCardExtModel struct {
		*defaultTPayinCardExtModel
	}
)

// NewTPayinCardExtModel returns a model for the database table.
func NewTPayinCardExtModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinCardExtModel {
	return &customTPayinCardExtModel{
		defaultTPayinCardExtModel: newTPayinCardExtModel(conn, c, opts...),
	}
}
