package logic

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/analytics/model"
	"trade_go/app/analytics/rpc/internal/svc"
	"trade_go/app/analytics/rpc/pb"
)

// ListExportTasksLogic 分页查询异步报表导出任务列表。
type ListExportTasksLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListExportTasksLogic 创建导出任务查询处理器。
func NewListExportTasksLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListExportTasksLogic {
	return &ListExportTasksLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListExportTasks 分页查询 t_report_export_task。
func (l *ListExportTasksLogic) ListExportTasks(in *pb.ListExportTasksReq) (*pb.ListExportTasksResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)
	var conds []string
	var args []any
	if in.RequesterType > 0 {
		conds = append(conds, "`requester_type` = ?")
		args = append(args, in.RequesterType)
	}
	if in.MerchantId > 0 {
		conds = append(conds, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	if in.Status > 0 {
		conds = append(conds, "`status` = ?")
		args = append(args, in.Status)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_report_export_task` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count export tasks: %v", err)
	}
	if total == 0 {
		return &pb.ListExportTasksResp{Total: 0}, nil
	}
	query := fmt.Sprintf("SELECT `id`,`export_no`,`requester_type`,`requester_id`,`merchant_id`,`report_type`,`file_format`,`filter_params`,`status`,`row_count`,`file_size_bytes`,`storage_path`,`file_sha256`,`is_masked`,`error_msg`,`expire_at`,`finished_at`,`created_at`,`updated_at` FROM `t_report_export_task` %s ORDER BY `id` DESC LIMIT ? OFFSET ?", where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	var rows []model.TReportExportTask
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list export tasks: %v", err)
	}
	items := make([]*pb.ExportTaskInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.ExportTaskInfo{
			Id:            uint64(r.Id),
			ExportNo:      r.ExportNo,
			RequesterType: int32(r.RequesterType),
			RequesterId:   uint64(r.RequesterId),
			MerchantId:    uint64(r.MerchantId),
			ReportType:    r.ReportType,
			FileFormat:    r.FileFormat,
			Status:        int32(r.Status),
			RowCount:      uint64(r.RowCount),
			FileSizeBytes: uint64(r.FileSizeBytes),
			StoragePath:   r.StoragePath,
			FileSha256:    r.FileSha256,
			ErrorMsg:      r.ErrorMsg,
			CreatedAt:     r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListExportTasksResp{Total: total, Items: items}, nil
}
