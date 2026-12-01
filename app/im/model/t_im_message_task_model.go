package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TImMessageTaskModel = (*customTImMessageTaskModel)(nil)

type (
	// TImMessageTaskModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTImMessageTaskModel.
	TImMessageTaskModel interface {
		tImMessageTaskModel
	}

	customTImMessageTaskModel struct {
		*defaultTImMessageTaskModel
	}
)

// NewTImMessageTaskModel returns a model for the database table.
func NewTImMessageTaskModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TImMessageTaskModel {
	return &customTImMessageTaskModel{
		defaultTImMessageTaskModel: newTImMessageTaskModel(conn, c, opts...),
	}
}
