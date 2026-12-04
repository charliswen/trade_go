package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// ListChannelSchedulesLogic 负责查询通道/MID/产品/路由规则的定时维护与营业时段计划列表。
type ListChannelSchedulesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListChannelSchedulesLogic 创建定时维护/营业计划查询处理器。
func NewListChannelSchedulesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelSchedulesLogic {
	return &ListChannelSchedulesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChannelSchedules 按生效对象类型、对象 ID 与启用状态查询 t_channel_schedule。
func (l *ListChannelSchedulesLogic) ListChannelSchedules(in *pb.ListChannelSchedulesReq) (*pb.ListChannelSchedulesResp, error) {
	where := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if in.ScopeType > 0 {
		where = append(where, "`scope_type` = ?")
		args = append(args, in.ScopeType)
	}
	if in.ScopeId > 0 {
		where = append(where, "`scope_id` = ?")
		args = append(args, in.ScopeId)
	}
	if in.Status > 0 {
		where = append(where, "`status` = ?")
		args = append(args, in.Status)
	}

	q := "SELECT `id`,`schedule_code`,`schedule_name`,`scope_type`,`scope_id`,`action_type`,`target_weight`,`schedule_type`," +
		"`timezone`,`weekdays`,`start_time`,`end_time`,`start_at`,`end_at`,`status`,`remark`,`created_at`,`updated_at` FROM `t_channel_schedule`"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY `id` ASC"

	var rows []model.TChannelSchedule
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query channel schedules failed: %v", err)
	}

	items := make([]*pb.ChannelScheduleInfo, 0, len(rows))
	for i := range rows {
		items = append(items, buildChannelScheduleInfo(&rows[i]))
	}
	return &pb.ListChannelSchedulesResp{Items: items}, nil
}

func buildChannelScheduleInfo(r *model.TChannelSchedule) *pb.ChannelScheduleInfo {
	if r == nil {
		return nil
	}
	info := &pb.ChannelScheduleInfo{
		Id:           uint64(r.Id),
		ScheduleCode: r.ScheduleCode,
		ScheduleName: r.ScheduleName,
		ScopeType:    int32(r.ScopeType),
		ScopeId:      uint64(r.ScopeId),
		ActionType:   int32(r.ActionType),
		TargetWeight: r.TargetWeight,
		ScheduleType: int32(r.ScheduleType),
		Timezone:     r.Timezone,
		Weekdays:     r.Weekdays,
		StartTime:    r.StartTime,
		EndTime:      r.EndTime,
		Status:       int32(r.Status),
		Remark:       r.Remark,
		CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339),
	}
	if r.StartAt.Valid {
		info.StartAt = r.StartAt.Time.UTC().Format(time.RFC3339)
	}
	if r.EndAt.Valid {
		info.EndAt = r.EndAt.Time.UTC().Format(time.RFC3339)
	}
	return info
}
