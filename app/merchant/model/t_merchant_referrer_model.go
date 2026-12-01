package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantReferrerModel = (*customTMerchantReferrerModel)(nil)

type (
	// TMerchantReferrerModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantReferrerModel.
	TMerchantReferrerModel interface {
		tMerchantReferrerModel
	}

	customTMerchantReferrerModel struct {
		*defaultTMerchantReferrerModel
	}
)

// NewTMerchantReferrerModel returns a model for the database table.
func NewTMerchantReferrerModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantReferrerModel {
	return &customTMerchantReferrerModel{
		defaultTMerchantReferrerModel: newTMerchantReferrerModel(conn, c, opts...),
	}
}
