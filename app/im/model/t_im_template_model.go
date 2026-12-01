package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TImTemplateModel = (*customTImTemplateModel)(nil)

type (
	// TImTemplateModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTImTemplateModel.
	TImTemplateModel interface {
		tImTemplateModel
	}

	customTImTemplateModel struct {
		*defaultTImTemplateModel
	}
)

// NewTImTemplateModel returns a model for the database table.
func NewTImTemplateModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TImTemplateModel {
	return &customTImTemplateModel{
		defaultTImTemplateModel: newTImTemplateModel(conn, c, opts...),
	}
}
