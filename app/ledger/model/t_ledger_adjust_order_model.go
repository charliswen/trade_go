package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerAdjustOrderModel = (*customTLedgerAdjustOrderModel)(nil)

type (
	// TLedgerAdjustOrderModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerAdjustOrderModel.
	TLedgerAdjustOrderModel interface {
		tLedgerAdjustOrderModel
		EvictCache(ctx context.Context, data *TLedgerAdjustOrder) error
	}

	customTLedgerAdjustOrderModel struct {
		*defaultTLedgerAdjustOrderModel
	}
)

// NewTLedgerAdjustOrderModel returns a model for the database table.
func NewTLedgerAdjustOrderModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerAdjustOrderModel {
	return &customTLedgerAdjustOrderModel{
		defaultTLedgerAdjustOrderModel: newTLedgerAdjustOrderModel(conn, c, opts...),
	}
}

// EvictCache 清理人工调账单主键、adjust_no 及 ext_request_id 唯一索引缓存。
func (m *customTLedgerAdjustOrderModel) EvictCache(ctx context.Context, data *TLedgerAdjustOrder) error {
	if data == nil {
		return nil
	}
	return m.DelCacheCtx(ctx,
		fmt.Sprintf("%s%v", cacheTLedgerAdjustOrderIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTLedgerAdjustOrderAdjustNoPrefix, data.AdjustNo),
		fmt.Sprintf("%s%v", cacheTLedgerAdjustOrderExtRequestIdPrefix, data.ExtRequestId),
	)
}
