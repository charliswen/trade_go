package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutConfirmModel = (*customTPayoutConfirmModel)(nil)

type (
	// TPayoutConfirmModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayoutConfirmModel.
	TPayoutConfirmModel interface {
		tPayoutConfirmModel
	}

	customTPayoutConfirmModel struct {
		*defaultTPayoutConfirmModel
	}
)

// NewTPayoutConfirmModel returns a model for the database table.
func NewTPayoutConfirmModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutConfirmModel {
	return &customTPayoutConfirmModel{
		defaultTPayoutConfirmModel: newTPayoutConfirmModel(conn, c, opts...),
	}
}
