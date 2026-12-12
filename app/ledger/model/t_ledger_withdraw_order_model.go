package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerWithdrawOrderModel = (*customTLedgerWithdrawOrderModel)(nil)

type (
	// TLedgerWithdrawOrderModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerWithdrawOrderModel.
	TLedgerWithdrawOrderModel interface {
		tLedgerWithdrawOrderModel
		EvictCache(ctx context.Context, data *TLedgerWithdrawOrder) error
	}

	customTLedgerWithdrawOrderModel struct {
		*defaultTLedgerWithdrawOrderModel
	}
)

// NewTLedgerWithdrawOrderModel returns a model for the database table.
func NewTLedgerWithdrawOrderModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerWithdrawOrderModel {
	return &customTLedgerWithdrawOrderModel{
		defaultTLedgerWithdrawOrderModel: newTLedgerWithdrawOrderModel(conn, c, opts...),
	}
}

// EvictCache 清理提现单主键、withdraw_no 及 ext_request_id 唯一索引缓存。
func (m *customTLedgerWithdrawOrderModel) EvictCache(ctx context.Context, data *TLedgerWithdrawOrder) error {
	if data == nil {
		return nil
	}
	return m.DelCacheCtx(ctx,
		fmt.Sprintf("%s%v", cacheTLedgerWithdrawOrderIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTLedgerWithdrawOrderWithdrawNoPrefix, data.WithdrawNo),
		fmt.Sprintf("%s%v", cacheTLedgerWithdrawOrderExtRequestIdPrefix, data.ExtRequestId),
	)
}
