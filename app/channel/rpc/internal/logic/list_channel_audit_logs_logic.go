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

// ListChannelAuditLogsLogic 负责分页查询通道配置变更、自动熔断/恢复及余额预警审计日志。
type ListChannelAuditLogsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListChannelAuditLogsLogic 创建通道审计日志查询处理器。
func NewListChannelAuditLogsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelAuditLogsLogic {
	return &ListChannelAuditLogsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChannelAuditLogs 按对象类型、通道编码、动作与触发来源分页检索 t_channel_audit_log。
func (l *ListChannelAuditLogsLogic) ListChannelAuditLogs(in *pb.ListChannelAuditLogsReq) (*pb.ListChannelAuditLogsResp, error) {
	page := in.Page
	if page <= 0 {
		page = 1
	}
	pageSize := in.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	offset := (page - 1) * pageSize

	where := make([]string, 0, 4)
	args := make([]any, 0, 6)
	if in.TargetType > 0 {
		where = append(where, "`target_type` = ?")
		args = append(args, in.TargetType)
	}
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		where = append(where, "`channel_code` = ?")
		args = append(args, ch)
	}
	if act := strings.ToUpper(strings.TrimSpace(in.Action)); act != "" {
		where = append(where, "`action` = ?")
		args = append(args, act)
	}
	if in.TriggerSource > 0 {
		where = append(where, "`trigger_source` = ?")
		args = append(args, in.TriggerSource)
	}

	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_channel_audit_log`"+whereSQL, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count channel audit logs failed: %v", err)
	}
	if total == 0 {
		return &pb.ListChannelAuditLogsResp{Total: 0}, nil
	}

	q := "SELECT `id`,`target_type`,`target_id`,`channel_code`,`action`,`before_data`,`after_data`,`trigger_source`,`operator_id`,`reason`,`created_at` " +
		"FROM `t_channel_audit_log`" + whereSQL + " ORDER BY `id` DESC LIMIT ? OFFSET ?"
	queryArgs := append(append([]any(nil), args...), pageSize, offset)

	var rows []model.TChannelAuditLog
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, queryArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "query channel audit logs failed: %v", err)
	}

	items := make([]*pb.ChannelAuditLogInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.ChannelAuditLogInfo{
			Id:            uint64(r.Id),
			TargetType:    int32(r.TargetType),
			TargetId:      uint64(r.TargetId),
			ChannelCode:   r.ChannelCode,
			Action:        r.Action,
			BeforeData:    r.BeforeData.String,
			AfterData:     r.AfterData.String,
			TriggerSource: int32(r.TriggerSource),
			OperatorId:    uint64(r.OperatorId),
			Reason:        r.Reason,
			CreatedAt:     r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListChannelAuditLogsResp{Total: total, Items: items}, nil
}
