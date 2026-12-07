package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerReconcileBatchModel = (*customTLedgerReconcileBatchModel)(nil)

type (
	// TLedgerReconcileBatchModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerReconcileBatchModel.
	TLedgerReconcileBatchModel interface {
		tLedgerReconcileBatchModel
		EvictCache(ctx context.Context, data *TLedgerReconcileBatch) error
	}

	customTLedgerReconcileBatchModel struct {
		*defaultTLedgerReconcileBatchModel
	}
)

// NewTLedgerReconcileBatchModel returns a model for the database table.
func NewTLedgerReconcileBatchModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerReconcileBatchModel {
	return &customTLedgerReconcileBatchModel{
		defaultTLedgerReconcileBatchModel: newTLedgerReconcileBatchModel(conn, c, opts...),
	}
}

// EvictCache 清理对账批次主键、batch_no 与通道账期业务币种唯一索引缓存。
func (m *customTLedgerReconcileBatchModel) EvictCache(ctx context.Context, data *TLedgerReconcileBatch) error {
	if data == nil {
		return nil
	}
	return m.DelCacheCtx(ctx,
		fmt.Sprintf("%s%v", cacheTLedgerReconcileBatchIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTLedgerReconcileBatchBatchNoPrefix, data.BatchNo),
		fmt.Sprintf("%s%v:%v:%v:%v", cacheTLedgerReconcileBatchChannelCodeReconcileDateBizTypeCurrencyPrefix, data.ChannelCode, data.ReconcileDate, data.BizType, data.Currency),
	)
}
