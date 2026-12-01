package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TImBotModel = (*customTImBotModel)(nil)

type (
	// TImBotModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTImBotModel.
	TImBotModel interface {
		tImBotModel
	}

	customTImBotModel struct {
		*defaultTImBotModel
	}
)

// NewTImBotModel returns a model for the database table.
func NewTImBotModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TImBotModel {
	return &customTImBotModel{
		defaultTImBotModel: newTImBotModel(conn, c, opts...),
	}
}
