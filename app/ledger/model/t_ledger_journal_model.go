package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerJournalModel = (*customTLedgerJournalModel)(nil)

type (
	// TLedgerJournalModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerJournalModel.
	TLedgerJournalModel interface {
		tLedgerJournalModel
	}

	customTLedgerJournalModel struct {
		*defaultTLedgerJournalModel
	}
)

// NewTLedgerJournalModel returns a model for the database table.
func NewTLedgerJournalModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerJournalModel {
	return &customTLedgerJournalModel{
		defaultTLedgerJournalModel: newTLedgerJournalModel(conn, c, opts...),
	}
}
