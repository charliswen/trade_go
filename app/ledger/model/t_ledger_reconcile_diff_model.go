package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerReconcileDiffModel = (*customTLedgerReconcileDiffModel)(nil)

type (
	// TLedgerReconcileDiffModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerReconcileDiffModel.
	TLedgerReconcileDiffModel interface {
		tLedgerReconcileDiffModel
		EvictCache(ctx context.Context, data *TLedgerReconcileDiff) error
	}

	customTLedgerReconcileDiffModel struct {
		*defaultTLedgerReconcileDiffModel
	}
)

// NewTLedgerReconcileDiffModel returns a model for the database table.
func NewTLedgerReconcileDiffModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerReconcileDiffModel {
	return &customTLedgerReconcileDiffModel{
		defaultTLedgerReconcileDiffModel: newTLedgerReconcileDiffModel(conn, c, opts...),
	}
}

// EvictCache 清理对账差错单主键与 diff_no 唯一索引缓存。
func (m *customTLedgerReconcileDiffModel) EvictCache(ctx context.Context, data *TLedgerReconcileDiff) error {
	if data == nil {
		return nil
	}
	return m.DelCacheCtx(ctx,
		fmt.Sprintf("%s%v", cacheTLedgerReconcileDiffIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTLedgerReconcileDiffDiffNoPrefix, data.DiffNo),
	)
}
