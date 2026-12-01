package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLogMerchantOperateModel = (*customTLogMerchantOperateModel)(nil)

type (
	// TLogMerchantOperateModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLogMerchantOperateModel.
	TLogMerchantOperateModel interface {
		tLogMerchantOperateModel
	}

	customTLogMerchantOperateModel struct {
		*defaultTLogMerchantOperateModel
	}
)

// NewTLogMerchantOperateModel returns a model for the database table.
func NewTLogMerchantOperateModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLogMerchantOperateModel {
	return &customTLogMerchantOperateModel{
		defaultTLogMerchantOperateModel: newTLogMerchantOperateModel(conn, c, opts...),
	}
}
