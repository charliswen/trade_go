package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// DeleteChannelScheduleLogic 负责按计划编码删除定时维护/营业计划并广播全集群热更新。
type DeleteChannelScheduleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeleteChannelScheduleLogic 创建定时维护/营业计划删除处理器。
func NewDeleteChannelScheduleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteChannelScheduleLogic {
	return &DeleteChannelScheduleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteChannelSchedule 删除指定 schedule_code 对应的计划记录并记录审计日志。
func (l *DeleteChannelScheduleLogic) DeleteChannelSchedule(in *pb.DeleteChannelScheduleReq) (*pb.DeleteChannelScheduleResp, error) {
	code := strings.TrimSpace(in.ScheduleCode)
	if code == "" {
		return nil, status.Error(codes.InvalidArgument, "schedule_code is required")
	}

	existing, err := l.svcCtx.ScheduleModel.FindOneByScheduleCode(l.ctx, code)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.DeleteChannelScheduleResp{Deleted: false}, nil
		}
		return nil, status.Errorf(codes.Internal, "query schedule %q failed: %v", code, err)
	}

	if err := l.svcCtx.ScheduleModel.Delete(l.ctx, existing.Id); err != nil {
		return nil, status.Errorf(codes.Internal, "delete schedule %q failed: %v", code, err)
	}
	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateSchedules(l.ctx, "delete_schedule:"+code)
	}
	if l.svcCtx.AuditLogModel != nil {
		beforeBytes, _ := json.Marshal(existing)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      existing.Id,
			Action:        "DELETE",
			BeforeData:    nullString(string(beforeBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        strings.TrimSpace(in.Reason),
		})
	}
	return &pb.DeleteChannelScheduleResp{Deleted: true}, nil
}
