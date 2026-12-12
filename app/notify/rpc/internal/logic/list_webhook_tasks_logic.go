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

// ListWebhookTasksLogic 负责按业务域、商户、单号、状态分页检索代收/代付商户异步 Webhook 通知任务。
type ListWebhookTasksLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListWebhookTasksLogic 创建通知任务分页查询处理器。
func NewListWebhookTasksLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListWebhookTasksLogic {
	return &ListWebhookTasksLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

const webhookTaskSelectCols = "`id`,`notify_no`,`trace_id`,`biz_type`,`event_type`,`order_no`,`merchant_order_no`,`merchant_id`,`app_id`,`notify_url`,`sign_type`,`payload_json`,`status`,`retry_count`,`max_retry_count`,`manual_resend_count`,`next_retry_at`,`last_http_status`,`last_response_body`,`last_error`,`succeeded_at`,`created_at`,`updated_at`"

// ListWebhookTasks 支持按 biz_domain/biz_type/单号前缀精准路由到单表，未指定域时安全联合检索代收与代付两张任务表。
func (l *ListWebhookTasksLogic) ListWebhookTasks(in *pb.ListWebhookTasksReq) (*pb.ListWebhookTasksResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	domain := dispatcher.NormalizeBizDomain(in.BizDomain)
	if domain == "" && in.BizType > 0 {
		if d, ok := dispatcher.ResolveDomainByBizType(in.BizType); ok {
			domain = d
		} else {
			return &pb.ListWebhookTasksResp{Total: 0}, nil
		}
	}
	if domain == "" {
		domain = dispatcher.InferDomainFromRef(in.NotifyNo, in.OrderNo)
	}

	var conds []string
	var args []any
	if in.MerchantId > 0 {
		conds = append(conds, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	if in.BizType > 0 {
		conds = append(conds, "`biz_type` = ?")
		args = append(args, in.BizType)
	}
	if orderNo := strings.TrimSpace(in.OrderNo); orderNo != "" {
		conds = append(conds, "`order_no` = ?")
		args = append(args, orderNo)
	}
	if notifyNo := strings.TrimSpace(in.NotifyNo); notifyNo != "" {
		conds = append(conds, "`notify_no` = ?")
		args = append(args, notifyNo)
	}
	if in.Status > 0 {
		conds = append(conds, "`status` = ?")
		args = append(args, in.Status)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var (
		total int64
		rows  []model.TNotifyPayinTask // 两张分表字段完全一致，共用扫描结构体
	)
	if domain == dispatcher.BizDomainPayin || domain == dispatcher.BizDomainPayout {
		table := "`t_notify_payin_task`"
		if domain == dispatcher.BizDomainPayout {
			table = "`t_notify_payout_task`"
		}
		if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM "+table+" "+where, args...); err != nil {
			return nil, status.Errorf(codes.Internal, "count %s webhook tasks: %v", domain, err)
		}
		if total == 0 {
			return &pb.ListWebhookTasksResp{Total: 0}, nil
		}
		query := fmt.Sprintf("SELECT %s FROM %s %s ORDER BY `id` DESC LIMIT ? OFFSET ?", webhookTaskSelectCols, table, where)
		listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
		if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
			return nil, status.Errorf(codes.Internal, "list %s webhook tasks: %v", domain, err)
		}
	} else {
		// 未限定业务域时联合两张表统计与按时间倒序分页
		var cntPayin, cntPayout int64
		if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &cntPayin, "SELECT COUNT(1) FROM `t_notify_payin_task` "+where, args...); err != nil {
			return nil, status.Errorf(codes.Internal, "count payin webhook tasks: %v", err)
		}
		if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &cntPayout, "SELECT COUNT(1) FROM `t_notify_payout_task` "+where, args...); err != nil {
			return nil, status.Errorf(codes.Internal, "count payout webhook tasks: %v", err)
		}
		total = cntPayin + cntPayout
		if total == 0 {
			return &pb.ListWebhookTasksResp{Total: 0}, nil
		}
		query := fmt.Sprintf(
			"SELECT %s FROM (SELECT %s FROM `t_notify_payin_task` %s UNION ALL SELECT %s FROM `t_notify_payout_task` %s) AS t ORDER BY t.`created_at` DESC, t.`id` DESC LIMIT ? OFFSET ?",
			webhookTaskSelectCols, webhookTaskSelectCols, where, webhookTaskSelectCols, where,
		)
		listArgs := make([]any, 0, len(args)*2+2)
		listArgs = append(listArgs, args...)
		listArgs = append(listArgs, args...)
		listArgs = append(listArgs, pageSize, (page-1)*pageSize)
		if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
			return nil, status.Errorf(codes.Internal, "list combined webhook tasks: %v", err)
		}
	}

	items := make([]*pb.WebhookTaskInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.WebhookTaskInfo{
			Id:                r.Id,
			NotifyNo:          r.NotifyNo,
			BizType:           int32(r.BizType),
			EventType:         r.EventType,
			OrderNo:           r.OrderNo,
			MerchantId:        r.MerchantId,
			NotifyUrl:         r.NotifyUrl,
			Status:            int32(r.Status),
			RetryCount:        uint32(r.RetryCount),
			ManualResendCount: uint32(r.ManualResendCount),
			LastHttpStatus:    int32(r.LastHttpStatus),
			CreatedAt:         r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListWebhookTasksResp{Total: total, Items: items}, nil
}

func normalizePage(page, pageSize int64) (int64, int64) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}
