package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerFreezeRecordModel = (*customTLedgerFreezeRecordModel)(nil)

type (
	// TLedgerFreezeRecordModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerFreezeRecordModel.
	TLedgerFreezeRecordModel interface {
		tLedgerFreezeRecordModel
	}

	customTLedgerFreezeRecordModel struct {
		*defaultTLedgerFreezeRecordModel
	}
)

// NewTLedgerFreezeRecordModel returns a model for the database table.
func NewTLedgerFreezeRecordModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerFreezeRecordModel {
	return &customTLedgerFreezeRecordModel{
		defaultTLedgerFreezeRecordModel: newTLedgerFreezeRecordModel(conn, c, opts...),
	}
}
