package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TOpsAuditLogModel = (*customTOpsAuditLogModel)(nil)

type (
	// TOpsAuditLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTOpsAuditLogModel.
	TOpsAuditLogModel interface {
		tOpsAuditLogModel
	}

	customTOpsAuditLogModel struct {
		*defaultTOpsAuditLogModel
	}
)

// NewTOpsAuditLogModel returns a model for the database table.
func NewTOpsAuditLogModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TOpsAuditLogModel {
	return &customTOpsAuditLogModel{
		defaultTOpsAuditLogModel: newTOpsAuditLogModel(conn, c, opts...),
	}
}
