package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TStatsMerchantBalanceDailyModel = (*customTStatsMerchantBalanceDailyModel)(nil)

type (
	// TStatsMerchantBalanceDailyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTStatsMerchantBalanceDailyModel.
	TStatsMerchantBalanceDailyModel interface {
		tStatsMerchantBalanceDailyModel
	}

	customTStatsMerchantBalanceDailyModel struct {
		*defaultTStatsMerchantBalanceDailyModel
	}
)

// NewTStatsMerchantBalanceDailyModel returns a model for the database table.
func NewTStatsMerchantBalanceDailyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TStatsMerchantBalanceDailyModel {
	return &customTStatsMerchantBalanceDailyModel{
		defaultTStatsMerchantBalanceDailyModel: newTStatsMerchantBalanceDailyModel(conn, c, opts...),
	}
}
