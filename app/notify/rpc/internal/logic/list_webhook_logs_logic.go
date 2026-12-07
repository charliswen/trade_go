package logic

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/notify/model"
	"trade_go/app/notify/rpc/internal/svc"
	"trade_go/app/notify/rpc/pb"
)

// ListWebhookLogsLogic 负责分页查询某条通知任务或订单的历次 HTTP 投递明细日志。
type ListWebhookLogsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListWebhookLogsLogic 创建投递明细查询处理器。
func NewListWebhookLogsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListWebhookLogsLogic {
	return &ListWebhookLogsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListWebhookLogs 分页查询 t_notify_webhook_log。
func (l *ListWebhookLogsLogic) ListWebhookLogs(in *pb.ListWebhookLogsReq) (*pb.ListWebhookLogsResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	var conds []string
	var args []any
	if notifyNo := strings.TrimSpace(in.NotifyNo); notifyNo != "" {
		conds = append(conds, "`notify_no` = ?")
		args = append(args, notifyNo)
	}
	if orderNo := strings.TrimSpace(in.OrderNo); orderNo != "" {
		conds = append(conds, "`order_no` = ?")
		args = append(args, orderNo)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_notify_webhook_log` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count webhook logs: %v", err)
	}
	if total == 0 {
		return &pb.ListWebhookLogsResp{Total: 0}, nil
	}

	query := fmt.Sprintf("SELECT `id`,`task_id`,`notify_no`,`order_no`,`merchant_id`,`attempt_no`,`trigger_type`,`operator_id`,`request_url`,`request_headers`,`http_status`,`response_body`,`is_success`,`error_msg`,`cost_ms`,`trace_id`,`created_at` FROM `t_notify_webhook_log` %s ORDER BY `id` DESC LIMIT ? OFFSET ?", where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	var rows []model.TNotifyWebhookLog
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list webhook logs: %v", err)
	}

	items := make([]*pb.WebhookLogInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.WebhookLogInfo{
			Id:           uint64(r.Id),
			NotifyNo:     r.NotifyNo,
			OrderNo:      r.OrderNo,
			AttemptNo:    uint32(r.AttemptNo),
			TriggerType:  int32(r.TriggerType),
			HttpStatus:   int32(r.HttpStatus),
			IsSuccess:    r.IsSuccess == 1,
			ResponseBody: r.ResponseBody.String,
			ErrorMsg:     r.ErrorMsg,
			CostMs:       uint32(r.CostMs),
			CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListWebhookLogsResp{Total: total, Items: items}, nil
}
