package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerFreezeRecordModel = (*customTLedgerFreezeRecordModel)(nil)

type (
	// TLedgerFreezeRecordModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerFreezeRecordModel.
	TLedgerFreezeRecordModel interface {
		tLedgerFreezeRecordModel
		EvictCache(ctx context.Context, data *TLedgerFreezeRecord) error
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

// EvictCache 清理冻结台账主键及 freeze_no 唯一索引缓存。
func (m *customTLedgerFreezeRecordModel) EvictCache(ctx context.Context, data *TLedgerFreezeRecord) error {
	if data == nil {
		return nil
	}
	return m.DelCacheCtx(ctx,
		fmt.Sprintf("%s%v", cacheTLedgerFreezeRecordIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTLedgerFreezeRecordFreezeNoPrefix, data.FreezeNo),
	)
}
