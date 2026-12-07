package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// UpsertHolidayLogic 幂等新增或更新结算节假日/调休工作日记录。
type UpsertHolidayLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertHolidayLogic 创建节假日写入处理器。
func NewUpsertHolidayLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertHolidayLogic {
	return &UpsertHolidayLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertHoliday 校验日期与类型并按 (country_code, calendar_date) 唯一键幂等写入。
func (l *UpsertHolidayLogic) UpsertHoliday(in *pb.UpsertHolidayReq) (*pb.UpsertHolidayResp, error) {
	entry, err := kernel.ValidateHolidayEntry(in.CountryCode, in.CalendarDate, int64(in.DayType), in.Name)
	if err != nil {
		return nil, mapKernelErr(err)
	}

	if _, err := l.svcCtx.DB.ExecCtx(l.ctx,
		`INSERT INTO t_holiday_calendar (country_code, calendar_date, day_type, name)
		 VALUES (?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE
		   day_type = VALUES(day_type),
		   name = VALUES(name)`,
		entry.CountryCode, entry.Date.Format("2006-01-02"), entry.DayType, entry.Name,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "upsert holiday failed: %v", err)
	}

	var row model.THolidayCalendar
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &row,
		`SELECT id, country_code, calendar_date, day_type, name, created_at
		   FROM t_holiday_calendar
		  WHERE country_code = ? AND calendar_date = ?`,
		entry.CountryCode, entry.Date.Format("2006-01-02"),
	); err != nil {
		return nil, status.Errorf(codes.Internal, "reload upserted holiday failed: %v", err)
	}
	_ = l.svcCtx.HolidayModel.EvictCache(l.ctx, &row)

	return &pb.UpsertHolidayResp{Holiday: holidayToPB(&row)}, nil
}
