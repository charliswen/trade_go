package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerCommissionStatementModel = (*customTLedgerCommissionStatementModel)(nil)

type (
	// TLedgerCommissionStatementModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerCommissionStatementModel.
	TLedgerCommissionStatementModel interface {
		tLedgerCommissionStatementModel
		EvictCache(ctx context.Context, data *TLedgerCommissionStatement) error
	}

	customTLedgerCommissionStatementModel struct {
		*defaultTLedgerCommissionStatementModel
	}
)

// NewTLedgerCommissionStatementModel returns a model for the database table.
func NewTLedgerCommissionStatementModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerCommissionStatementModel {
	return &customTLedgerCommissionStatementModel{
		defaultTLedgerCommissionStatementModel: newTLedgerCommissionStatementModel(conn, c, opts...),
	}
}

// EvictCache 清理返佣结算单主键、statement_no 与受益人账期币种唯一索引缓存。
func (m *customTLedgerCommissionStatementModel) EvictCache(ctx context.Context, data *TLedgerCommissionStatement) error {
	if data == nil {
		return nil
	}
	return m.DelCacheCtx(ctx,
		fmt.Sprintf("%s%v", cacheTLedgerCommissionStatementIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTLedgerCommissionStatementStatementNoPrefix, data.StatementNo),
		fmt.Sprintf("%s%v:%v:%v:%v", cacheTLedgerCommissionStatementBeneficiaryTypeBeneficiaryIdPeriodKeyCurrencyPrefix, data.BeneficiaryType, data.BeneficiaryId, data.PeriodKey, data.Currency),
	)
}
