package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantConfigTemplateModel = (*customTMerchantConfigTemplateModel)(nil)

type (
	// TMerchantConfigTemplateModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantConfigTemplateModel.
	TMerchantConfigTemplateModel interface {
		tMerchantConfigTemplateModel
	}

	customTMerchantConfigTemplateModel struct {
		*defaultTMerchantConfigTemplateModel
	}
)

// NewTMerchantConfigTemplateModel returns a model for the database table.
func NewTMerchantConfigTemplateModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantConfigTemplateModel {
	return &customTMerchantConfigTemplateModel{
		defaultTMerchantConfigTemplateModel: newTMerchantConfigTemplateModel(conn, c, opts...),
	}
}
