package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ops/model"
	"trade_go/app/ops/rpc/internal/svc"
	"trade_go/app/ops/rpc/pb"
)

// ListOpsAuditLogsLogic 实现平台运维配置变更审计日志分页查询。
type ListOpsAuditLogsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListOpsAuditLogsLogic 创建审计日志查询逻辑实例。
func NewListOpsAuditLogsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListOpsAuditLogsLogic {
	return &ListOpsAuditLogsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListOpsAuditLogs 按动作、目标类型、目标标识与操作人筛选平台运维变更审计记录（按时间倒序）。
func (l *ListOpsAuditLogsLogic) ListOpsAuditLogs(in *pb.ListOpsAuditLogsReq) (*pb.ListOpsAuditLogsResp, error) {
	var rows []model.TOpsAuditLog
	const q = "SELECT `id`,`action`,`target_type`,`target_id`,`operator`,`reason`,`before_json`,`after_json`,`created_at` " +
		"FROM `t_ops_audit_log` ORDER BY `id` DESC LIMIT 2000"
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q); err != nil {
		return nil, err
	}

	actFilter := strings.ToLower(strings.TrimSpace(in.GetAction()))
	typeFilter := strings.ToLower(strings.TrimSpace(in.GetTargetType()))
	idFilter := strings.ToLower(strings.TrimSpace(in.GetTargetId()))
	opFilter := strings.ToLower(strings.TrimSpace(in.GetOperator()))

	filtered := make([]*pb.OpsAuditLogInfo, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		if actFilter != "" && strings.ToLower(r.Action) != actFilter {
			continue
		}
		if typeFilter != "" && strings.ToLower(r.TargetType) != typeFilter {
			continue
		}
		if idFilter != "" && !strings.Contains(strings.ToLower(r.TargetId), idFilter) {
			continue
		}
		if opFilter != "" && !strings.Contains(strings.ToLower(r.Operator), opFilter) {
			continue
		}
		filtered = append(filtered, &pb.OpsAuditLogInfo{
			Id:         r.Id,
			Action:     r.Action,
			TargetType: r.TargetType,
			TargetId:   r.TargetId,
			Operator:   r.Operator,
			Reason:     r.Reason,
			BeforeJson: r.BeforeJson.String,
			AfterJson:  r.AfterJson.String,
			CreatedAt:  formatTimeUTC(r.CreatedAt),
		})
	}

	total := int64(len(filtered))
	page, pageSize := normalizePage(in.GetPage(), in.GetPageSize())
	start := int((page - 1) * pageSize)
	if start >= len(filtered) {
		return &pb.ListOpsAuditLogsResp{Items: nil, Total: total}, nil
	}
	end := start + int(pageSize)
	if end > len(filtered) {
		end = len(filtered)
	}
	return &pb.ListOpsAuditLogsResp{
		Items: filtered[start:end],
		Total: total,
	}, nil
}
