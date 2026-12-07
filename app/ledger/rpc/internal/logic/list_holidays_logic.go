package logic

import (
	"context"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// ListHolidaysLogic 查询结算节假日与调休工作日历。
type ListHolidaysLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListHolidaysLogic 创建节假日日历查询处理器。
func NewListHolidaysLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListHolidaysLogic {
	return &ListHolidaysLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListHolidays 支持按国家/地区码、日期区间与日期类型分页筛选节假日记录。
func (l *ListHolidaysLogic) ListHolidays(in *pb.ListHolidaysReq) (*pb.ListHolidaysResp, error) {
	cond := sq.And{}
	if cc := strings.ToUpper(strings.TrimSpace(in.CountryCode)); cc != "" {
		cond = append(cond, sq.Eq{"country_code": cc})
	}
	if sd := strings.TrimSpace(in.StartDate); sd != "" {
		dt, err := parseRequiredDate(sd, "start_date")
		if err != nil {
			return nil, err
		}
		cond = append(cond, sq.GtOrEq{"calendar_date": dt.Format("2006-01-02")})
	}
	if ed := strings.TrimSpace(in.EndDate); ed != "" {
		dt, err := parseRequiredDate(ed, "end_date")
		if err != nil {
			return nil, err
		}
		cond = append(cond, sq.LtOrEq{"calendar_date": dt.Format("2006-01-02")})
	}
	if in.DayType > 0 {
		if in.DayType != 1 && in.DayType != 2 {
			return nil, status.Error(codes.InvalidArgument, "day_type must be 1(off) or 2(workday)")
		}
		cond = append(cond, sq.Eq{"day_type": in.DayType})
	}

	total, rows, err := queryPagedRows[*model.THolidayCalendar](
		l.ctx, l.svcCtx.DB, "t_holiday_calendar",
		[]string{"id", "country_code", "calendar_date", "day_type", "name", "created_at"},
		cond, "calendar_date ASC, id ASC", in.Page, in.PageSize,
	)
	if err != nil {
		return nil, err
	}

	items := make([]*pb.HolidayInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, holidayToPB(r))
	}
	return &pb.ListHolidaysResp{Total: total, Items: items}, nil
}
