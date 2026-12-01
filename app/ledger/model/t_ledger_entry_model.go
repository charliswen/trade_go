package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerEntryModel = (*customTLedgerEntryModel)(nil)

type (
	// TLedgerEntryModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerEntryModel.
	TLedgerEntryModel interface {
		tLedgerEntryModel
	}

	customTLedgerEntryModel struct {
		*defaultTLedgerEntryModel
	}
)

// NewTLedgerEntryModel returns a model for the database table.
func NewTLedgerEntryModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerEntryModel {
	return &customTLedgerEntryModel{
		defaultTLedgerEntryModel: newTLedgerEntryModel(conn, c, opts...),
	}
}
