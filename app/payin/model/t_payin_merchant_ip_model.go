package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinMerchantIpModel = (*customTPayinMerchantIpModel)(nil)

type (
	// TPayinMerchantIpModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayinMerchantIpModel.
	TPayinMerchantIpModel interface {
		tPayinMerchantIpModel
	}

	customTPayinMerchantIpModel struct {
		*defaultTPayinMerchantIpModel
	}
)

// NewTPayinMerchantIpModel returns a model for the database table.
func NewTPayinMerchantIpModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinMerchantIpModel {
	return &customTPayinMerchantIpModel{
		defaultTPayinMerchantIpModel: newTPayinMerchantIpModel(conn, c, opts...),
	}
}
