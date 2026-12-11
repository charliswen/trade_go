package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TOpsDomainModel = (*customTOpsDomainModel)(nil)

type (
	// TOpsDomainModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTOpsDomainModel.
	TOpsDomainModel interface {
		tOpsDomainModel
	}

	customTOpsDomainModel struct {
		*defaultTOpsDomainModel
	}
)

// NewTOpsDomainModel returns a model for the database table.
func NewTOpsDomainModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TOpsDomainModel {
	return &customTOpsDomainModel{
		defaultTOpsDomainModel: newTOpsDomainModel(conn, c, opts...),
	}
}
