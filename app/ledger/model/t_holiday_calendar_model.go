package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ THolidayCalendarModel = (*customTHolidayCalendarModel)(nil)

type (
	// THolidayCalendarModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTHolidayCalendarModel.
	THolidayCalendarModel interface {
		tHolidayCalendarModel
		EvictCache(ctx context.Context, data *THolidayCalendar) error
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

// EvictCache 清理节假日日历主键及国家+日期唯一索引缓存。
func (m *customTHolidayCalendarModel) EvictCache(ctx context.Context, data *THolidayCalendar) error {
	if data == nil {
		return nil
	}
	return m.DelCacheCtx(ctx,
		fmt.Sprintf("%s%v", cacheTHolidayCalendarIdPrefix, data.Id),
		fmt.Sprintf("%s%v:%v", cacheTHolidayCalendarCountryCodeCalendarDatePrefix, data.CountryCode, data.CalendarDate),
	)
}
