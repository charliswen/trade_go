package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TImCommandLogModel = (*customTImCommandLogModel)(nil)

type (
	// TImCommandLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTImCommandLogModel.
	TImCommandLogModel interface {
		tImCommandLogModel
	}

	customTImCommandLogModel struct {
		*defaultTImCommandLogModel
	}
)

// NewTImCommandLogModel returns a model for the database table.
func NewTImCommandLogModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TImCommandLogModel {
	return &customTImCommandLogModel{
		defaultTImCommandLogModel: newTImCommandLogModel(conn, c, opts...),
	}
}
