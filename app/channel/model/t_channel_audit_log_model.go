package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelAuditLogModel = (*customTChannelAuditLogModel)(nil)

type (
	// TChannelAuditLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelAuditLogModel.
	TChannelAuditLogModel interface {
		tChannelAuditLogModel
	}

	customTChannelAuditLogModel struct {
		*defaultTChannelAuditLogModel
	}
)

// NewTChannelAuditLogModel returns a model for the database table.
func NewTChannelAuditLogModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelAuditLogModel {
	return &customTChannelAuditLogModel{
		defaultTChannelAuditLogModel: newTChannelAuditLogModel(conn, c, opts...),
	}
}
