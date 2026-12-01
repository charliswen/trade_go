package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinDisputeModel = (*customTPayinDisputeModel)(nil)

type (
	// TPayinDisputeModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayinDisputeModel.
	TPayinDisputeModel interface {
		tPayinDisputeModel
	}

	customTPayinDisputeModel struct {
		*defaultTPayinDisputeModel
	}
)

// NewTPayinDisputeModel returns a model for the database table.
func NewTPayinDisputeModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinDisputeModel {
	return &customTPayinDisputeModel{
		defaultTPayinDisputeModel: newTPayinDisputeModel(conn, c, opts...),
	}
}
