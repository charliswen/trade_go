package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutOrderLogModel = (*customTPayoutOrderLogModel)(nil)

type (
	// TPayoutOrderLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayoutOrderLogModel.
	TPayoutOrderLogModel interface {
		tPayoutOrderLogModel
	}

	customTPayoutOrderLogModel struct {
		*defaultTPayoutOrderLogModel
	}
)

// NewTPayoutOrderLogModel returns a model for the database table.
func NewTPayoutOrderLogModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutOrderLogModel {
	return &customTPayoutOrderLogModel{
		defaultTPayoutOrderLogModel: newTPayoutOrderLogModel(conn, c, opts...),
	}
}
