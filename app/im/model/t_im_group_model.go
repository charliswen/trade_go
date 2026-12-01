package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TImGroupModel = (*customTImGroupModel)(nil)

type (
	// TImGroupModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTImGroupModel.
	TImGroupModel interface {
		tImGroupModel
	}

	customTImGroupModel struct {
		*defaultTImGroupModel
	}
)

// NewTImGroupModel returns a model for the database table.
func NewTImGroupModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TImGroupModel {
	return &customTImGroupModel{
		defaultTImGroupModel: newTImGroupModel(conn, c, opts...),
	}
}
