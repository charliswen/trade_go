package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutPartialRefundModel = (*customTPayoutPartialRefundModel)(nil)

type (
	// TPayoutPartialRefundModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayoutPartialRefundModel.
	TPayoutPartialRefundModel interface {
		tPayoutPartialRefundModel
	}

	customTPayoutPartialRefundModel struct {
		*defaultTPayoutPartialRefundModel
	}
)

// NewTPayoutPartialRefundModel returns a model for the database table.
func NewTPayoutPartialRefundModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutPartialRefundModel {
	return &customTPayoutPartialRefundModel{
		defaultTPayoutPartialRefundModel: newTPayoutPartialRefundModel(conn, c, opts...),
	}
}
