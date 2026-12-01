package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinPreDisputeModel = (*customTPayinPreDisputeModel)(nil)

type (
	// TPayinPreDisputeModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayinPreDisputeModel.
	TPayinPreDisputeModel interface {
		tPayinPreDisputeModel
	}

	customTPayinPreDisputeModel struct {
		*defaultTPayinPreDisputeModel
	}
)

// NewTPayinPreDisputeModel returns a model for the database table.
func NewTPayinPreDisputeModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinPreDisputeModel {
	return &customTPayinPreDisputeModel{
		defaultTPayinPreDisputeModel: newTPayinPreDisputeModel(conn, c, opts...),
	}
}
