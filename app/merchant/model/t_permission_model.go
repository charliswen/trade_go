package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPermissionModel = (*customTPermissionModel)(nil)

type (
	// TPermissionModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPermissionModel.
	TPermissionModel interface {
		tPermissionModel
	}

	customTPermissionModel struct {
		*defaultTPermissionModel
	}
)

// NewTPermissionModel returns a model for the database table.
func NewTPermissionModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPermissionModel {
	return &customTPermissionModel{
		defaultTPermissionModel: newTPermissionModel(conn, c, opts...),
	}
}
