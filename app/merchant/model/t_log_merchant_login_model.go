package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLogMerchantLoginModel = (*customTLogMerchantLoginModel)(nil)

type (
	// TLogMerchantLoginModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLogMerchantLoginModel.
	TLogMerchantLoginModel interface {
		tLogMerchantLoginModel
	}

	customTLogMerchantLoginModel struct {
		*defaultTLogMerchantLoginModel
	}
)

// NewTLogMerchantLoginModel returns a model for the database table.
func NewTLogMerchantLoginModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLogMerchantLoginModel {
	return &customTLogMerchantLoginModel{
		defaultTLogMerchantLoginModel: newTLogMerchantLoginModel(conn, c, opts...),
	}
}
