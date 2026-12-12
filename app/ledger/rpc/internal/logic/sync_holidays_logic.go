package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

const (
	defaultNagerTimeoutMs = 10000
	maxNagerRespBytes     = 2 << 20 // 2 MiB 安全读取上限
)

// SyncHolidaysLogic 仅在非生产环境且显式启用内网/开发出站开关时，从配置的 Nager.Date 地址拉取全年节假日。
// 生产环境（Mode == "pro"）受 PCI DSS 零公网出站红线约束，必须使用 ImportHolidays 离线 JSON 导入接口。
type SyncHolidaysLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSyncHolidaysLogic 创建节假日同步处理器。
func NewSyncHolidaysLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SyncHolidaysLogic {
	return &SyncHolidaysLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SyncHolidays 请求配置的 Nager.Date PublicHolidays 接口，清洗合并后按 overwrite 策略入库（默认跳过已有日期以保留人工调整）。
func (l *SyncHolidaysLogic) SyncHolidays(in *pb.SyncHolidaysReq) (*pb.SyncHolidaysResp, error) {
	if strings.EqualFold(strings.TrimSpace(l.svcCtx.Config.Mode), "pro") || !l.svcCtx.Config.HolidaySync.AllowOutbound {
		return nil, status.Error(codes.FailedPrecondition, "outbound holiday sync is disabled by PCI DSS policy; please use offline JSON import (ImportHolidays)")
	}

	cc := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	if len(cc) != 2 || cc[0] < 'A' || cc[0] > 'Z' || cc[1] < 'A' || cc[1] > 'Z' {
		return nil, status.Error(codes.InvalidArgument, "country_code must be 2 ASCII letters (e.g. BR, US, SG)")
	}
	if in.Year < 2000 || in.Year > 2100 {
		return nil, status.Error(codes.InvalidArgument, "year must be in [2000, 2100]")
	}

	baseURL := strings.TrimRight(strings.TrimSpace(l.svcCtx.Config.HolidaySync.BaseURL), "/")
	if baseURL == "" {
		return nil, status.Error(codes.FailedPrecondition, "HolidaySync.BaseURL is empty; configure an internal mirror or use offline JSON import")
	}
	timeoutMs := l.svcCtx.Config.HolidaySync.TimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = defaultNagerTimeoutMs
	}

	endpoint := fmt.Sprintf("%s/api/v3/PublicHolidays/%d/%s", baseURL, in.Year, cc)
	req, err := http.NewRequestWithContext(l.ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "build holiday sync request failed: %v", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "trade-go-ledger/1.0")

	client := &http.Client{Timeout: time.Duration(timeoutMs) * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "fetch holidays from Nager.Date failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent {
		return &pb.SyncHolidaysResp{}, nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, status.Errorf(codes.InvalidArgument, "country_code %s or year %d is not supported by Nager.Date", cc, in.Year)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, status.Errorf(codes.Unavailable, "Nager.Date returned HTTP %d", resp.StatusCode)
	}

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, maxNagerRespBytes))
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "read Nager.Date response failed: %v", err)
	}

	var rawItems []kernel.NagerHolidayItem
	if err := json.Unmarshal(rawBody, &rawItems); err != nil {
		return nil, status.Errorf(codes.Unavailable, "decode Nager.Date JSON failed: %v", err)
	}

	entries, err := kernel.NormalizeNagerHolidays(cc, int(in.Year), rawItems, in.IncludeRegional)
	if err != nil {
		return nil, mapKernelErr(err)
	}

	startDate := fmt.Sprintf("%04d-01-01", in.Year)
	endDate := fmt.Sprintf("%04d-12-31", in.Year)

	var insertedCount, updatedCount, skippedCount uint32
	var evictTargets []*model.THolidayCalendar

	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		var existingRows []*model.THolidayCalendar
		if err := session.QueryRowsCtx(ctx, &existingRows,
			`SELECT id, country_code, calendar_date, day_type, name, created_at
			   FROM t_holiday_calendar
			  WHERE country_code = ? AND calendar_date >= ? AND calendar_date <= ?
			    FOR UPDATE`,
			cc, startDate, endDate,
		); err != nil {
			return err
		}

		existingByDate := make(map[string]*model.THolidayCalendar, len(existingRows))
		for _, r := range existingRows {
			existingByDate[r.CalendarDate.UTC().Format("2006-01-02")] = r
		}

		for _, e := range entries {
			ds := e.Date.Format("2006-01-02")
			prev, exists := existingByDate[ds]
			if !exists {
				if _, err := session.ExecCtx(ctx,
					`INSERT INTO t_holiday_calendar (country_code, calendar_date, day_type, name)
					 VALUES (?, ?, ?, ?)`,
					e.CountryCode, ds, e.DayType, e.Name,
				); err != nil {
					return err
				}
				insertedCount++
				continue
			}

			if !in.Overwrite {
				skippedCount++
				continue
			}

			if _, err := session.ExecCtx(ctx,
				`UPDATE t_holiday_calendar
				    SET day_type = ?, name = ?
				  WHERE id = ?`,
				e.DayType, e.Name, prev.Id,
			); err != nil {
				return err
			}
			updatedCount++
			evictTargets = append(evictTargets, prev)
		}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	var savedRows []*model.THolidayCalendar
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &savedRows,
		`SELECT id, country_code, calendar_date, day_type, name, created_at
		   FROM t_holiday_calendar
		  WHERE country_code = ? AND calendar_date >= ? AND calendar_date <= ?
		  ORDER BY calendar_date ASC, id ASC`,
		cc, startDate, endDate,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "reload synced holidays failed: %v", err)
	}

	for _, prev := range evictTargets {
		_ = l.svcCtx.HolidayModel.EvictCache(l.ctx, prev)
	}
	items := make([]*pb.HolidayInfo, 0, len(savedRows))
	for _, r := range savedRows {
		_ = l.svcCtx.HolidayModel.EvictCache(l.ctx, r)
		items = append(items, holidayToPB(r))
	}

	return &pb.SyncHolidaysResp{
		FetchedCount:  uint32(len(entries)),
		InsertedCount: insertedCount,
		UpdatedCount:  updatedCount,
		SkippedCount:  skippedCount,
		Items:         items,
	}, nil
}
