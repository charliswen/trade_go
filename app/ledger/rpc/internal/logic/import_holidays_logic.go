package logic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/outbox"
)

const maxImportHolidayItems = 1000

// ImportHolidaysLogic 离线批量导入年度法定节假日与调休工作日历（满足 PCI DSS 账务服务零公网出站红线）。
type ImportHolidaysLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewImportHolidaysLogic 创建离线节假日批量导入处理器。
func NewImportHolidaysLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ImportHolidaysLogic {
	return &ImportHolidaysLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ImportHolidays 校验并按 (country_code, calendar_date) 排序加锁批量写入节假日日历，同时清理缓存与落盘审计 Outbox。
func (l *ImportHolidaysLogic) ImportHolidays(in *pb.ImportHolidaysReq) (*pb.ImportHolidaysResp, error) {
	if len(in.Items) == 0 {
		return nil, status.Error(codes.InvalidArgument, "items must not be empty")
	}
	if len(in.Items) > maxImportHolidayItems {
		return nil, status.Errorf(codes.InvalidArgument, "items count exceeds limit (%d)", maxImportHolidayItems)
	}
	if in.Year != 0 && (in.Year < 2000 || in.Year > 2100) {
		return nil, status.Error(codes.InvalidArgument, "year must be in [2000, 2100] when specified")
	}

	defaultCC := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	if defaultCC != "" && (len(defaultCC) != 2 || defaultCC[0] < 'A' || defaultCC[0] > 'Z' || defaultCC[1] < 'A' || defaultCC[1] > 'Z') {
		return nil, status.Error(codes.InvalidArgument, "country_code must be empty or 2 ASCII letters")
	}

	type holidayKey struct {
		CountryCode string
		DateStr     string
	}
	dedup := make(map[holidayKey]*kernel.HolidayEntry, len(in.Items))
	for idx, raw := range in.Items {
		if raw == nil {
			continue
		}
		cc := strings.ToUpper(strings.TrimSpace(raw.CountryCode))
		if cc == "" {
			cc = defaultCC
		}
		dayType := int64(raw.DayType)
		if dayType == 0 {
			dayType = kernel.HolidayTypeOff
		}
		entry, err := kernel.ValidateHolidayEntry(cc, raw.CalendarDate, dayType, raw.Name)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "item[%d]: %v", idx, err)
		}
		if in.Year != 0 && entry.Date.Year() != int(in.Year) {
			return nil, status.Errorf(codes.InvalidArgument, "item[%d] date %s does not match year %d", idx, entry.Date.Format("2006-01-02"), in.Year)
		}
		key := holidayKey{
			CountryCode: entry.CountryCode,
			DateStr:     entry.Date.Format("2006-01-02"),
		}
		dedup[key] = entry
	}
	if len(dedup) == 0 {
		return nil, status.Error(codes.InvalidArgument, "no valid holiday items provided")
	}

	// 按 (country_code, calendar_date) 升序排列，保证事务内行锁加锁顺序严格一致，避免并发死锁
	entries := make([]*kernel.HolidayEntry, 0, len(dedup))
	for _, e := range dedup {
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].CountryCode != entries[j].CountryCode {
			return entries[i].CountryCode < entries[j].CountryCode
		}
		return entries[i].Date.Before(entries[j].Date)
	})

	var insertedCount, updatedCount, skippedCount uint32
	var evictTargets []*model.THolidayCalendar

	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		for _, e := range entries {
			ds := e.Date.Format("2006-01-02")
			var existing model.THolidayCalendar
			err := session.QueryRowCtx(ctx, &existing,
				`SELECT id, country_code, calendar_date, day_type, name, created_at
				   FROM t_holiday_calendar
				  WHERE country_code = ? AND calendar_date = ?
				    FOR UPDATE`,
				e.CountryCode, ds,
			)
			if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, sqlx.ErrNotFound) {
				return err
			}
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
				if _, insErr := session.ExecCtx(ctx,
					`INSERT INTO t_holiday_calendar (country_code, calendar_date, day_type, name)
					 VALUES (?, ?, ?, ?)`,
					e.CountryCode, ds, e.DayType, e.Name,
				); insErr != nil {
					return insErr
				}
				insertedCount++
				continue
			}

			if !in.Overwrite {
				skippedCount++
				continue
			}

			if _, updErr := session.ExecCtx(ctx,
				`UPDATE t_holiday_calendar
				    SET day_type = ?, name = ?
				  WHERE id = ?`,
				e.DayType, e.Name, existing.Id,
			); updErr != nil {
				return updErr
			}
			updatedCount++
			copyRow := existing
			evictTargets = append(evictTargets, &copyRow)
		}

		// 写入离线导入审计 Outbox 事件，确保合规可追溯
		aggID := defaultCC
		if aggID == "" {
			aggID = "GLOBAL"
		}
		if in.Year > 0 {
			aggID = fmt.Sprintf("%s-%d", aggID, in.Year)
		}
		return outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.holidays_imported", aggID, map[string]any{
			"country_code":   defaultCC,
			"year":           in.Year,
			"overwrite":      in.Overwrite,
			"total_count":    len(entries),
			"inserted_count": insertedCount,
			"updated_count":  updatedCount,
			"skipped_count":  skippedCount,
			"operator_id":    in.OperatorId,
		})
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	// 清理受影响旧记录缓存，并重载返回最新记录列表
	for _, prev := range evictTargets {
		_ = l.svcCtx.HolidayModel.EvictCache(l.ctx, prev)
	}
	items := make([]*pb.HolidayInfo, 0, len(entries))
	for _, e := range entries {
		var row model.THolidayCalendar
		if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &row,
			`SELECT id, country_code, calendar_date, day_type, name, created_at
			   FROM t_holiday_calendar
			  WHERE country_code = ? AND calendar_date = ?`,
			e.CountryCode, e.Date.Format("2006-01-02"),
		); err == nil {
			_ = l.svcCtx.HolidayModel.EvictCache(l.ctx, &row)
			items = append(items, holidayToPB(&row))
		}
	}

	return &pb.ImportHolidaysResp{
		TotalCount:    uint32(len(entries)),
		InsertedCount: insertedCount,
		UpdatedCount:  updatedCount,
		SkippedCount:  skippedCount,
		Items:         items,
	}, nil
}
