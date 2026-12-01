package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutOrderModel = (*customTPayoutOrderModel)(nil)

type (
	// TPayoutOrderModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayoutOrderModel.
	TPayoutOrderModel interface {
		tPayoutOrderModel
	}

	customTPayoutOrderModel struct {
		*defaultTPayoutOrderModel
	}
)

// NewTPayoutOrderModel returns a model for the database table.
func NewTPayoutOrderModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutOrderModel {
	return &customTPayoutOrderModel{
		defaultTPayoutOrderModel: newTPayoutOrderModel(conn, c, opts...),
	}
}
