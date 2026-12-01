package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPaymentMethodModel = (*customTPaymentMethodModel)(nil)

type (
	// TPaymentMethodModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPaymentMethodModel.
	TPaymentMethodModel interface {
		tPaymentMethodModel
	}

	customTPaymentMethodModel struct {
		*defaultTPaymentMethodModel
	}
)

// NewTPaymentMethodModel returns a model for the database table.
func NewTPaymentMethodModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPaymentMethodModel {
	return &customTPaymentMethodModel{
		defaultTPaymentMethodModel: newTPaymentMethodModel(conn, c, opts...),
	}
}
