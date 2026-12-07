package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerAdvanceRecordModel = (*customTLedgerAdvanceRecordModel)(nil)

type (
	// TLedgerAdvanceRecordModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerAdvanceRecordModel.
	TLedgerAdvanceRecordModel interface {
		tLedgerAdvanceRecordModel
		EvictCache(ctx context.Context, data *TLedgerAdvanceRecord) error
	}

	customTLedgerAdvanceRecordModel struct {
		*defaultTLedgerAdvanceRecordModel
	}
)

// NewTLedgerAdvanceRecordModel returns a model for the database table.
func NewTLedgerAdvanceRecordModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerAdvanceRecordModel {
	return &customTLedgerAdvanceRecordModel{
		defaultTLedgerAdvanceRecordModel: newTLedgerAdvanceRecordModel(conn, c, opts...),
	}
}

// EvictCache 清理预支台账主键及 advance_no 唯一索引缓存。
func (m *customTLedgerAdvanceRecordModel) EvictCache(ctx context.Context, data *TLedgerAdvanceRecord) error {
	if data == nil {
		return nil
	}
	return m.DelCacheCtx(ctx,
		fmt.Sprintf("%s%v", cacheTLedgerAdvanceRecordIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTLedgerAdvanceRecordAdvanceNoPrefix, data.AdvanceNo),
	)
}
