package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TAccountModel = (*customTAccountModel)(nil)

type (
	// TAccountModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTAccountModel.
	TAccountModel interface {
		tAccountModel
	}

	customTAccountModel struct {
		*defaultTAccountModel
	}
)

// NewTAccountModel returns a model for the database table.
func NewTAccountModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TAccountModel {
	return &customTAccountModel{
		defaultTAccountModel: newTAccountModel(conn, c, opts...),
	}
}
