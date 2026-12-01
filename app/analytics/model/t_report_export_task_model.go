package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TReportExportTaskModel = (*customTReportExportTaskModel)(nil)

type (
	// TReportExportTaskModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTReportExportTaskModel.
	TReportExportTaskModel interface {
		tReportExportTaskModel
	}

	customTReportExportTaskModel struct {
		*defaultTReportExportTaskModel
	}
)

// NewTReportExportTaskModel returns a model for the database table.
func NewTReportExportTaskModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TReportExportTaskModel {
	return &customTReportExportTaskModel{
		defaultTReportExportTaskModel: newTReportExportTaskModel(conn, c, opts...),
	}
}
