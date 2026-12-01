package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinOrderLogModel = (*customTPayinOrderLogModel)(nil)

type (
	// TPayinOrderLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayinOrderLogModel.
	TPayinOrderLogModel interface {
		tPayinOrderLogModel
	}

	customTPayinOrderLogModel struct {
		*defaultTPayinOrderLogModel
	}
)

// NewTPayinOrderLogModel returns a model for the database table.
func NewTPayinOrderLogModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinOrderLogModel {
	return &customTPayinOrderLogModel{
		defaultTPayinOrderLogModel: newTPayinOrderLogModel(conn, c, opts...),
	}
}
