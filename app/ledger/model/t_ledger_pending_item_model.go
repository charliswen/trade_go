package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerPendingItemModel = (*customTLedgerPendingItemModel)(nil)

type (
	// TLedgerPendingItemModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerPendingItemModel.
	TLedgerPendingItemModel interface {
		tLedgerPendingItemModel
	}

	customTLedgerPendingItemModel struct {
		*defaultTLedgerPendingItemModel
	}
)

// NewTLedgerPendingItemModel returns a model for the database table.
func NewTLedgerPendingItemModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerPendingItemModel {
	return &customTLedgerPendingItemModel{
		defaultTLedgerPendingItemModel: newTLedgerPendingItemModel(conn, c, opts...),
	}
}
