package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinRefundModel = (*customTPayinRefundModel)(nil)

type (
	// TPayinRefundModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayinRefundModel.
	TPayinRefundModel interface {
		tPayinRefundModel
	}

	customTPayinRefundModel struct {
		*defaultTPayinRefundModel
	}
)

// NewTPayinRefundModel returns a model for the database table.
func NewTPayinRefundModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinRefundModel {
	return &customTPayinRefundModel{
		defaultTPayinRefundModel: newTPayinRefundModel(conn, c, opts...),
	}
}
