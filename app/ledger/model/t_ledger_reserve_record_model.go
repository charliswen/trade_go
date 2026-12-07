package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerReserveRecordModel = (*customTLedgerReserveRecordModel)(nil)

type (
	// TLedgerReserveRecordModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerReserveRecordModel.
	TLedgerReserveRecordModel interface {
		tLedgerReserveRecordModel
		EvictCache(ctx context.Context, data *TLedgerReserveRecord) error
	}

	customTLedgerReserveRecordModel struct {
		*defaultTLedgerReserveRecordModel
	}
)

// NewTLedgerReserveRecordModel returns a model for the database table.
func NewTLedgerReserveRecordModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerReserveRecordModel {
	return &customTLedgerReserveRecordModel{
		defaultTLedgerReserveRecordModel: newTLedgerReserveRecordModel(conn, c, opts...),
	}
}

// EvictCache 清理保证金台账主键及 reserve_no 唯一索引缓存。
func (m *customTLedgerReserveRecordModel) EvictCache(ctx context.Context, data *TLedgerReserveRecord) error {
	if data == nil {
		return nil
	}
	return m.DelCacheCtx(ctx,
		fmt.Sprintf("%s%v", cacheTLedgerReserveRecordIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTLedgerReserveRecordReserveNoPrefix, data.ReserveNo),
	)
}
