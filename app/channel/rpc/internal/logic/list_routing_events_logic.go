package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// ListRoutingEventsLogic 查询通道切换事件与熔断状态迁移日志（剥离出路由容灾/熔断/计划窗口事件，避免与配置审计混杂）。
type ListRoutingEventsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListRoutingEventsLogic 创建通道切换事件查询处理器。
func NewListRoutingEventsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListRoutingEventsLogic {
	return &ListRoutingEventsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListRoutingEvents 按通道编码、事件类型、币种、触发来源与时间范围分页查询切换与熔断事件。
func (l *ListRoutingEventsLogic) ListRoutingEvents(in *pb.ListRoutingEventsReq) (*pb.ListRoutingEventsResp, error) {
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

	where := []string{
		"(`action` IN ('CIRCUIT_OPEN','CIRCUIT_HALF_OPEN','CIRCUIT_RECOVER','ROUTE_FAILOVER','SCHEDULE_SWITCH','BIND_GROUP_POLICY') OR `target_type` = 5)",
	}
	args := make([]any, 0, 8)
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		where = append(where, "`channel_code` = ?")
		args = append(args, ch)
	}
	if ev := strings.ToUpper(strings.TrimSpace(in.EventType)); ev != "" {
		where = append(where, "`action` = ?")
		args = append(args, ev)
	}
	if ccy := strings.ToUpper(strings.TrimSpace(in.Currency)); ccy != "" {
		// 兼容 JSON 快照中 currency / Currency 键
		like := `%"` + ccy + `"%`
		where = append(where, "(`after_data` LIKE ? OR `before_data` LIKE ?)")
		args = append(args, like, like)
	}
	if in.TriggerSource > 0 {
		where = append(where, "`trigger_source` = ?")
		args = append(args, in.TriggerSource)
	}
	if st := strings.TrimSpace(in.StartTime); st != "" {
		t, err := parseFlexibleTime(st)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid start_time %q: %v", st, err)
		}
		where = append(where, "`created_at` >= ?")
		args = append(args, t)
	}
	if et := strings.TrimSpace(in.EndTime); et != "" {
		t, err := parseFlexibleTime(et)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid end_time %q: %v", et, err)
		}
		where = append(where, "`created_at` <= ?")
		args = append(args, t)
	}

	whereSQL := " WHERE " + strings.Join(where, " AND ")
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_channel_audit_log`"+whereSQL, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count routing events failed: %v", err)
	}
	if total == 0 {
		return &pb.ListRoutingEventsResp{Total: 0}, nil
	}

	q := "SELECT `id`,`target_type`,`target_id`,`channel_code`,`action`,`before_data`,`after_data`,`trigger_source`,`operator_id`,`reason`,`created_at` " +
		"FROM `t_channel_audit_log`" + whereSQL + " ORDER BY `id` DESC LIMIT ? OFFSET ?"
	queryArgs := append(append([]any(nil), args...), pageSize, offset)

	var rows []model.TChannelAuditLog
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, queryArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "query routing events failed: %v", err)
	}

	items := make([]*pb.RoutingEventInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.RoutingEventInfo{
			Id:            uint64(r.Id),
			EventType:     r.Action,
			ChannelCode:   r.ChannelCode,
			TargetId:      uint64(r.TargetId),
			TargetType:    int32(r.TargetType),
			TriggerSource: int32(r.TriggerSource),
			OperatorId:    uint64(r.OperatorId),
			Reason:        r.Reason,
			BeforeData:    r.BeforeData.String,
			AfterData:     r.AfterData.String,
			CreatedAt:     r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListRoutingEventsResp{Total: total, Items: items}, nil
}
