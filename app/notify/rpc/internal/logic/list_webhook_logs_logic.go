package logic

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/notify/dispatcher"
	"trade_go/app/notify/model"
	"trade_go/app/notify/rpc/internal/svc"
	"trade_go/app/notify/rpc/pb"
)

// ListWebhookLogsLogic 负责按业务域分页查询某条通知任务或订单的历次 HTTP 投递明细日志。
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

const webhookLogSelectCols = "`id`,`task_id`,`notify_no`,`order_no`,`merchant_id`,`attempt_no`,`trigger_type`,`operator_id`,`request_url`,`request_headers`,`http_status`,`response_body`,`is_success`,`error_msg`,`cost_ms`,`trace_id`,`created_at`"

// ListWebhookLogs 支持按 biz_domain/biz_type/单号前缀直查代收或代付日志表，未指定域时安全联合查询两表。
func (l *ListWebhookLogsLogic) ListWebhookLogs(in *pb.ListWebhookLogsReq) (*pb.ListWebhookLogsResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	domain := dispatcher.NormalizeBizDomain(in.BizDomain)
	if domain == "" && in.BizType > 0 {
		if d, ok := dispatcher.ResolveDomainByBizType(in.BizType); ok {
			domain = d
		} else {
			return &pb.ListWebhookLogsResp{Total: 0}, nil
		}
	}
	if domain == "" {
		domain = dispatcher.InferDomainFromRef(in.NotifyNo, in.OrderNo)
	}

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

	var (
		total int64
		rows  []model.TNotifyPayinLog // 两张日志表结构完全一致，共用扫描结构体
	)
	if domain == dispatcher.BizDomainPayin || domain == dispatcher.BizDomainPayout {
		table := "`t_notify_payin_log`"
		if domain == dispatcher.BizDomainPayout {
			table = "`t_notify_payout_log`"
		}
		if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM "+table+" "+where, args...); err != nil {
			return nil, status.Errorf(codes.Internal, "count %s webhook logs: %v", domain, err)
		}
		if total == 0 {
			return &pb.ListWebhookLogsResp{Total: 0}, nil
		}
		query := fmt.Sprintf("SELECT %s FROM %s %s ORDER BY `id` DESC LIMIT ? OFFSET ?", webhookLogSelectCols, table, where)
		listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
		if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
			return nil, status.Errorf(codes.Internal, "list %s webhook logs: %v", domain, err)
		}
	} else {
		var cntPayin, cntPayout int64
		if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &cntPayin, "SELECT COUNT(1) FROM `t_notify_payin_log` "+where, args...); err != nil {
			return nil, status.Errorf(codes.Internal, "count payin webhook logs: %v", err)
		}
		if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &cntPayout, "SELECT COUNT(1) FROM `t_notify_payout_log` "+where, args...); err != nil {
			return nil, status.Errorf(codes.Internal, "count payout webhook logs: %v", err)
		}
		total = cntPayin + cntPayout
		if total == 0 {
			return &pb.ListWebhookLogsResp{Total: 0}, nil
		}
		query := fmt.Sprintf(
			"SELECT %s FROM (SELECT %s FROM `t_notify_payin_log` %s UNION ALL SELECT %s FROM `t_notify_payout_log` %s) AS l ORDER BY l.`created_at` DESC, l.`id` DESC LIMIT ? OFFSET ?",
			webhookLogSelectCols, webhookLogSelectCols, where, webhookLogSelectCols, where,
		)
		listArgs := make([]any, 0, len(args)*2+2)
		listArgs = append(listArgs, args...)
		listArgs = append(listArgs, args...)
		listArgs = append(listArgs, pageSize, (page-1)*pageSize)
		if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
			return nil, status.Errorf(codes.Internal, "list combined webhook logs: %v", err)
		}
	}

	items := make([]*pb.WebhookLogInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.WebhookLogInfo{
			Id:           r.Id,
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
