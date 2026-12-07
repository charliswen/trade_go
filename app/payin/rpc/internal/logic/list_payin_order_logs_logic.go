package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
)

// ListPayinOrderLogsLogic 按平台代收单号分页查询完整状态流转轨迹。
type ListPayinOrderLogsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayinOrderLogsLogic 创建代收轨迹查询处理器。
func NewListPayinOrderLogsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinOrderLogsLogic {
	return &ListPayinOrderLogsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayinOrderLogs 分页查询 t_payin_order_log。
func (l *ListPayinOrderLogsLogic) ListPayinOrderLogs(in *pb.ListPayinOrderLogsReq) (*pb.ListPayinOrderLogsResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	if orderNo == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no is required")
	}
	page, pageSize := normalizePage(in.Page, in.PageSize)

	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_payin_order_log` WHERE `order_no` = ?", orderNo); err != nil {
		return nil, status.Errorf(codes.Internal, "count payin order logs: %v", err)
	}
	if total == 0 {
		return &pb.ListPayinOrderLogsResp{Total: 0}, nil
	}

	var rows []model.TPayinOrderLog
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`order_no`,`merchant_id`,`event_type`,`from_status`,`to_status`,`channel_code`,`channel_log_id`,`notify_no`,`operator_type`,`operator_id`,`trace_id`,`result_code`,`remark`,`created_at` FROM `t_payin_order_log` WHERE `order_no` = ? ORDER BY `id` ASC LIMIT ? OFFSET ?",
		orderNo, pageSize, (page-1)*pageSize,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "list payin order logs: %v", err)
	}

	items := make([]*pb.PayinOrderLogInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.PayinOrderLogInfo{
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
	return &pb.ListPayinOrderLogsResp{Total: total, Items: items}, nil
}
