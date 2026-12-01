package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerFxOrderModel = (*customTLedgerFxOrderModel)(nil)

type (
	// TLedgerFxOrderModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerFxOrderModel.
	TLedgerFxOrderModel interface {
		tLedgerFxOrderModel
	}

	customTLedgerFxOrderModel struct {
		*defaultTLedgerFxOrderModel
	}
)

// NewTLedgerFxOrderModel returns a model for the database table.
func NewTLedgerFxOrderModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerFxOrderModel {
	return &customTLedgerFxOrderModel{
		defaultTLedgerFxOrderModel: newTLedgerFxOrderModel(conn, c, opts...),
	}
}
