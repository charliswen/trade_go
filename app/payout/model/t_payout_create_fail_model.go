package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutCreateFailModel = (*customTPayoutCreateFailModel)(nil)

type (
	// TPayoutCreateFailModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayoutCreateFailModel.
	TPayoutCreateFailModel interface {
		tPayoutCreateFailModel
	}

	customTPayoutCreateFailModel struct {
		*defaultTPayoutCreateFailModel
	}
)

// NewTPayoutCreateFailModel returns a model for the database table.
func NewTPayoutCreateFailModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutCreateFailModel {
	return &customTPayoutCreateFailModel{
		defaultTPayoutCreateFailModel: newTPayoutCreateFailModel(conn, c, opts...),
	}
}
