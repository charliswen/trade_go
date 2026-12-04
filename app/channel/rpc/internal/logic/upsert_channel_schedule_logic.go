package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/governor"
	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// UpsertChannelScheduleLogic 负责新增或更新通道定时维护/营业计划窗口，并触发全集群热更新。
type UpsertChannelScheduleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertChannelScheduleLogic 创建定时维护/营业计划写入处理器。
func NewUpsertChannelScheduleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertChannelScheduleLogic {
	return &UpsertChannelScheduleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertChannelSchedule 校验 IANA 时区、时间段合法性并落库 t_channel_schedule，写后自动广播热更新。
func (l *UpsertChannelScheduleLogic) UpsertChannelSchedule(in *pb.UpsertChannelScheduleReq) (*pb.UpsertChannelScheduleResp, error) {
	code := strings.TrimSpace(in.ScheduleCode)
	name := strings.TrimSpace(in.ScheduleName)
	if code == "" || name == "" {
		return nil, status.Error(codes.InvalidArgument, "schedule_code and schedule_name are required")
	}

	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "UTC"
	}

	var (
		startAtNull sql.NullTime
		endAtNull   sql.NullTime
		startAtPtr  *time.Time
		endAtPtr    *time.Time
	)
	if s := strings.TrimSpace(in.StartAt); s != "" {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid start_at %q (expect RFC3339): %v", s, err)
		}
		utc := t.UTC()
		startAtNull = sql.NullTime{Time: utc, Valid: true}
		startAtPtr = &utc
	}
	if s := strings.TrimSpace(in.EndAt); s != "" {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid end_at %q (expect RFC3339): %v", s, err)
		}
		utc := t.UTC()
		endAtNull = sql.NullTime{Time: utc, Valid: true}
		endAtPtr = &utc
	}

	spec := governor.ScheduleSpec{
		ScheduleCode: code,
		ScheduleName: name,
		ScopeType:    int64(in.ScopeType),
		ScopeID:      int64(in.ScopeId),
		ActionType:   int64(in.ActionType),
		TargetWeight: in.TargetWeight,
		ScheduleType: int64(in.ScheduleType),
		Timezone:     tz,
		Weekdays:     strings.TrimSpace(in.Weekdays),
		StartTime:    strings.TrimSpace(in.StartTime),
		EndTime:      strings.TrimSpace(in.EndTime),
		StartAt:      startAtPtr,
		EndAt:        endAtPtr,
	}
	if err := governor.ValidateScheduleSpec(spec); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}

	existing, findErr := l.svcCtx.ScheduleModel.FindOneByScheduleCode(l.ctx, code)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query schedule %q failed: %v", code, findErr)
	}

	row := &model.TChannelSchedule{
		ScheduleCode: code,
		ScheduleName: name,
		ScopeType:    int64(in.ScopeType),
		ScopeId:      int64(in.ScopeId),
		ActionType:   int64(in.ActionType),
		TargetWeight: in.TargetWeight,
		ScheduleType: int64(in.ScheduleType),
		Timezone:     tz,
		Weekdays:     strings.TrimSpace(in.Weekdays),
		StartTime:    strings.TrimSpace(in.StartTime),
		EndTime:      strings.TrimSpace(in.EndTime),
		StartAt:      startAtNull,
		EndAt:        endAtNull,
		Status:       st,
		Remark:       strings.TrimSpace(in.Remark),
	}

	action := "CREATE"
	var beforeSnap string
	if existing == nil {
		res, err := l.svcCtx.ScheduleModel.Insert(l.ctx, row)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert schedule %q failed: %v", code, err)
		}
		if id, err := res.LastInsertId(); err == nil {
			row.Id = id
		}
	} else {
		action = "UPDATE"
		if b, err := json.Marshal(existing); err == nil {
			beforeSnap = string(b)
		}
		row.Id = existing.Id
		if err := l.svcCtx.ScheduleModel.Update(l.ctx, row); err != nil {
			return nil, status.Errorf(codes.Internal, "update schedule %q failed: %v", code, err)
		}
	}

	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateSchedules(l.ctx, "upsert_schedule:"+code)
	}
	if l.svcCtx.AuditLogModel != nil {
		afterBytes, _ := json.Marshal(row)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      row.Id,
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(string(afterBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        row.Remark,
		})
	}

	if reloaded, err := l.svcCtx.ScheduleModel.FindOneByScheduleCode(l.ctx, code); err == nil && reloaded != nil {
		row = reloaded
	}
	return &pb.UpsertChannelScheduleResp{Schedule: buildChannelScheduleInfo(row)}, nil
}
