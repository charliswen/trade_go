package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TRiskProviderModel = (*customTRiskProviderModel)(nil)

type (
	// TRiskProviderModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTRiskProviderModel.
	TRiskProviderModel interface {
		tRiskProviderModel
	}

	customTRiskProviderModel struct {
		*defaultTRiskProviderModel
	}
)

// NewTRiskProviderModel returns a model for the database table.
func NewTRiskProviderModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRiskProviderModel {
	return &customTRiskProviderModel{
		defaultTRiskProviderModel: newTRiskProviderModel(conn, c, opts...),
	}
}
