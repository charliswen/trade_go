package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinCreateFailModel = (*customTPayinCreateFailModel)(nil)

type (
	// TPayinCreateFailModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayinCreateFailModel.
	TPayinCreateFailModel interface {
		tPayinCreateFailModel
	}

	customTPayinCreateFailModel struct {
		*defaultTPayinCreateFailModel
	}
)

// NewTPayinCreateFailModel returns a model for the database table.
func NewTPayinCreateFailModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinCreateFailModel {
	return &customTPayinCreateFailModel{
		defaultTPayinCreateFailModel: newTPayinCreateFailModel(conn, c, opts...),
	}
}
