package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TOpsConfigModel = (*customTOpsConfigModel)(nil)

type (
	// TOpsConfigModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTOpsConfigModel.
	TOpsConfigModel interface {
		tOpsConfigModel
	}

	customTOpsConfigModel struct {
		*defaultTOpsConfigModel
	}
)

// NewTOpsConfigModel returns a model for the database table.
func NewTOpsConfigModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TOpsConfigModel {
	return &customTOpsConfigModel{
		defaultTOpsConfigModel: newTOpsConfigModel(conn, c, opts...),
	}
}
