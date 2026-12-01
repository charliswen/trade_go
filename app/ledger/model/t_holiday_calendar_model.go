package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ THolidayCalendarModel = (*customTHolidayCalendarModel)(nil)

type (
	// THolidayCalendarModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTHolidayCalendarModel.
	THolidayCalendarModel interface {
		tHolidayCalendarModel
	}

	customTHolidayCalendarModel struct {
		*defaultTHolidayCalendarModel
	}
)

// NewTHolidayCalendarModel returns a model for the database table.
func NewTHolidayCalendarModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) THolidayCalendarModel {
	return &customTHolidayCalendarModel{
		defaultTHolidayCalendarModel: newTHolidayCalendarModel(conn, c, opts...),
	}
}
