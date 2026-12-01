package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelScheduleModel = (*customTChannelScheduleModel)(nil)

type (
	// TChannelScheduleModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelScheduleModel.
	TChannelScheduleModel interface {
		tChannelScheduleModel
	}

	customTChannelScheduleModel struct {
		*defaultTChannelScheduleModel
	}
)

// NewTChannelScheduleModel returns a model for the database table.
func NewTChannelScheduleModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelScheduleModel {
	return &customTChannelScheduleModel{
		defaultTChannelScheduleModel: newTChannelScheduleModel(conn, c, opts...),
	}
}
