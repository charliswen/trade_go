package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerPendingDeductModel = (*customTLedgerPendingDeductModel)(nil)

type (
	// TLedgerPendingDeductModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerPendingDeductModel.
	TLedgerPendingDeductModel interface {
		tLedgerPendingDeductModel
	}

	customTLedgerPendingDeductModel struct {
		*defaultTLedgerPendingDeductModel
	}
)

// NewTLedgerPendingDeductModel returns a model for the database table.
func NewTLedgerPendingDeductModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerPendingDeductModel {
	return &customTLedgerPendingDeductModel{
		defaultTLedgerPendingDeductModel: newTLedgerPendingDeductModel(conn, c, opts...),
	}
}
