package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerCommissionRuleModel = (*customTLedgerCommissionRuleModel)(nil)

type (
	// TLedgerCommissionRuleModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerCommissionRuleModel.
	TLedgerCommissionRuleModel interface {
		tLedgerCommissionRuleModel
	}

	customTLedgerCommissionRuleModel struct {
		*defaultTLedgerCommissionRuleModel
	}
)

// NewTLedgerCommissionRuleModel returns a model for the database table.
func NewTLedgerCommissionRuleModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerCommissionRuleModel {
	return &customTLedgerCommissionRuleModel{
		defaultTLedgerCommissionRuleModel: newTLedgerCommissionRuleModel(conn, c, opts...),
	}
}
