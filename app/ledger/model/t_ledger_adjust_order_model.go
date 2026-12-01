package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerAdjustOrderModel = (*customTLedgerAdjustOrderModel)(nil)

type (
	// TLedgerAdjustOrderModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerAdjustOrderModel.
	TLedgerAdjustOrderModel interface {
		tLedgerAdjustOrderModel
	}

	customTLedgerAdjustOrderModel struct {
		*defaultTLedgerAdjustOrderModel
	}
)

// NewTLedgerAdjustOrderModel returns a model for the database table.
func NewTLedgerAdjustOrderModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerAdjustOrderModel {
	return &customTLedgerAdjustOrderModel{
		defaultTLedgerAdjustOrderModel: newTLedgerAdjustOrderModel(conn, c, opts...),
	}
}
