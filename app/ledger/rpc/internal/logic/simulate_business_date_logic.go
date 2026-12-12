package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// SimulateBusinessDateLogic 基于 t_holiday_calendar 为财务运营提供 T+N 工作日结算日交互试算，逐日展示跳过与调休明细。
type SimulateBusinessDateLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSimulateBusinessDateLogic 创建 T+N 工作日试算处理器。
func NewSimulateBusinessDateLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SimulateBusinessDateLogic {
	return &SimulateBusinessDateLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SimulateBusinessDate 计算从 base_date 起经过 days 个工作日后的结算日期，并输出期间每一天的休市/调休判定说明。
func (l *SimulateBusinessDateLogic) SimulateBusinessDate(in *pb.SimulateBusinessDateReq) (*pb.SimulateBusinessDateResp, error) {
	days := int(in.Days)
	if days < 0 || days > 90 {
		return nil, status.Error(codes.InvalidArgument, "days must be in [0, 90]")
	}
	cc := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	baseStr := strings.TrimSpace(in.BaseDate)
	base := time.Now().UTC().Truncate(24 * time.Hour)
	if baseStr != "" {
		parsed, err := time.Parse("2006-01-02", baseStr)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "base_date must be YYYY-MM-DD")
		}
		base = parsed.UTC()
	}

	windowEnd := base.AddDate(0, 0, days*3+45)
	var rows []struct {
		CountryCode  string    `db:"country_code"`
		CalendarDate time.Time `db:"calendar_date"`
		DayType      int64     `db:"day_type"`
		Name         string    `db:"name"`
	}
	var err error
	if cc != "" {
		err = l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
			`SELECT country_code, calendar_date, day_type, name
			   FROM t_holiday_calendar
			  WHERE country_code IN ('', ?) AND calendar_date >= ? AND calendar_date <= ?`,
			cc, base.Format("2006-01-02"), windowEnd.Format("2006-01-02"),
		)
	} else {
		err = l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
			`SELECT country_code, calendar_date, day_type, name
			   FROM t_holiday_calendar
			  WHERE country_code = '' AND calendar_date >= ? AND calendar_date <= ?`,
			base.Format("2006-01-02"), windowEnd.Format("2006-01-02"),
		)
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "query holiday calendar for simulation failed: %v", err)
	}

	overrides := make(map[string]int64, len(rows))
	names := make(map[string]string, len(rows))
	for _, r := range rows {
		if r.CountryCode == "" {
			k := r.CalendarDate.UTC().Format("2006-01-02")
			overrides[k] = r.DayType
			names[k] = r.Name
		}
	}
	for _, r := range rows {
		if r.CountryCode != "" {
			k := r.CalendarDate.UTC().Format("2006-01-02")
			overrides[k] = r.DayType
			names[k] = r.Name
		}
	}

	cur := base
	added := 0
	skipped := int32(0)
	steps := make([]*pb.BusinessDateStepInfo, 0, days*2)
	for added < days {
		cur = cur.AddDate(0, 0, 1)
		key := cur.Format("2006-01-02")
		isWork := kernel.IsBusinessDay(cur, overrides)
		reason := "常规工作日"
		if ov, ok := overrides[key]; ok {
			if ov == kernel.HolidayTypeOff {
				reason = "节假日休市"
				if names[key] != "" {
					reason = "休市：" + names[key]
				}
			} else if ov == kernel.HolidayTypeWorkday {
				reason = "调休工作日"
				if names[key] != "" {
					reason = "调休上班：" + names[key]
				}
			}
		} else if !isWork {
			reason = "周末休市"
		}
		steps = append(steps, &pb.BusinessDateStepInfo{
			Date:      key,
			IsWorkday: isWork,
			Reason:    reason,
		})
		if isWork {
			added++
		} else {
			skipped++
		}
	}

	return &pb.SimulateBusinessDateResp{
		CountryCode: cc,
		BaseDate:    base.Format("2006-01-02"),
		Days:        int32(days),
		SettleDate:  cur.Format("2006-01-02"),
		SkippedDays: skipped,
		Steps:       steps,
	}, nil
}
