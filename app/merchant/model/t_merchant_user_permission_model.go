package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantUserPermissionModel = (*customTMerchantUserPermissionModel)(nil)

type (
	// TMerchantUserPermissionModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantUserPermissionModel.
	TMerchantUserPermissionModel interface {
		tMerchantUserPermissionModel
	}

	customTMerchantUserPermissionModel struct {
		*defaultTMerchantUserPermissionModel
	}
)

// NewTMerchantUserPermissionModel returns a model for the database table.
func NewTMerchantUserPermissionModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantUserPermissionModel {
	return &customTMerchantUserPermissionModel{
		defaultTMerchantUserPermissionModel: newTMerchantUserPermissionModel(conn, c, opts...),
	}
}
