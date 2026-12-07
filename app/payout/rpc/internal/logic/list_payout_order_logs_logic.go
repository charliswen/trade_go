package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// ListPayoutOrderLogsLogic 按代付单号分页查询完整状态变更轨迹。
type ListPayoutOrderLogsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutOrderLogsLogic 创建代付轨迹查询处理器。
func NewListPayoutOrderLogsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutOrderLogsLogic {
	return &ListPayoutOrderLogsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutOrderLogs 分页查询 t_payout_order_log。
func (l *ListPayoutOrderLogsLogic) ListPayoutOrderLogs(in *pb.ListPayoutOrderLogsReq) (*pb.ListPayoutOrderLogsResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	if orderNo == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no is required")
	}
	page, pageSize := normalizePage(in.Page, in.PageSize)

	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_payout_order_log` WHERE `order_no` = ?", orderNo); err != nil {
		return nil, status.Errorf(codes.Internal, "count payout order logs: %v", err)
	}
	if total == 0 {
		return &pb.ListPayoutOrderLogsResp{Total: 0}, nil
	}
	var rows []model.TPayoutOrderLog
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`order_no`,`merchant_id`,`event_type`,`from_status`,`to_status`,`channel_code`,`channel_log_id`,`notify_no`,`operator_type`,`operator_id`,`trace_id`,`result_code`,`remark`,`created_at` FROM `t_payout_order_log` WHERE `order_no` = ? ORDER BY `id` ASC LIMIT ? OFFSET ?",
		orderNo, pageSize, (page-1)*pageSize,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "list payout order logs: %v", err)
	}
	items := make([]*pb.PayoutOrderLogInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.PayoutOrderLogInfo{
			Id:           uint64(r.Id),
			OrderNo:      r.OrderNo,
			MerchantId:   uint64(r.MerchantId),
			EventType:    int32(r.EventType),
			FromStatus:   int32(r.FromStatus),
			ToStatus:     int32(r.ToStatus),
			ChannelCode:  r.ChannelCode,
			ChannelLogId: uint64(r.ChannelLogId),
			NotifyNo:     r.NotifyNo,
			OperatorType: int32(r.OperatorType),
			OperatorId:   uint64(r.OperatorId),
			TraceId:      r.TraceId,
			ResultCode:   r.ResultCode,
			Remark:       r.Remark,
			CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListPayoutOrderLogsResp{Total: total, Items: items}, nil
}
