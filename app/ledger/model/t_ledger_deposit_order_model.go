package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerDepositOrderModel = (*customTLedgerDepositOrderModel)(nil)

type (
	// TLedgerDepositOrderModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerDepositOrderModel.
	TLedgerDepositOrderModel interface {
		tLedgerDepositOrderModel
		EvictCache(ctx context.Context, data *TLedgerDepositOrder) error
	}

	customTLedgerDepositOrderModel struct {
		*defaultTLedgerDepositOrderModel
	}
)

// NewTLedgerDepositOrderModel returns a model for the database table.
func NewTLedgerDepositOrderModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerDepositOrderModel {
	return &customTLedgerDepositOrderModel{
		defaultTLedgerDepositOrderModel: newTLedgerDepositOrderModel(conn, c, opts...),
	}
}

// EvictCache 清理内充单主键、deposit_no 及 ext_request_id 唯一索引缓存。
func (m *customTLedgerDepositOrderModel) EvictCache(ctx context.Context, data *TLedgerDepositOrder) error {
	if data == nil {
		return nil
	}
	return m.DelCacheCtx(ctx,
		fmt.Sprintf("%s%v", cacheTLedgerDepositOrderIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTLedgerDepositOrderDepositNoPrefix, data.DepositNo),
		fmt.Sprintf("%s%v", cacheTLedgerDepositOrderExtRequestIdPrefix, data.ExtRequestId),
	)
}
