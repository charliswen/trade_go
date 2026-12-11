package logic

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// ListChannelTradeLogsLogic 负责按单号、TraceID、通道编码、动作与超时状态分页检索脱敏上游报文与 T1~T4 耗时日志。
type ListChannelTradeLogsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListChannelTradeLogsLogic 创建通道报文日志检索处理器。
func NewListChannelTradeLogsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelTradeLogsLogic {
	return &ListChannelTradeLogsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChannelTradeLogs 支持按 biz_type（1:代收日志 t_channel_payin_log；2:代付日志 t_channel_payout_log）分页查询。
func (l *ListChannelTradeLogsLogic) ListChannelTradeLogs(in *pb.ListChannelTradeLogsReq) (*pb.ListChannelTradeLogsResp, error) {
	bizType := in.BizType
	if bizType != 1 && bizType != 2 {
		return nil, status.Error(codes.InvalidArgument, "biz_type must be 1 (payin) or 2 (payout)")
	}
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

	where := make([]string, 0, 7)
	args := make([]any, 0, 9)
	if v := strings.TrimSpace(in.OrderNo); v != "" {
		where = append(where, "`order_no` = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(in.ChannelOrderNo); v != "" {
		where = append(where, "`channel_order_no` = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(in.TraceId); v != "" {
		where = append(where, "`trace_id` = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(in.ChannelCode); v != "" {
		where = append(where, "`channel_code` = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(in.AccountCode); v != "" {
		where = append(where, "`account_code` = ?")
		args = append(args, v)
	}
	if v := strings.ToUpper(strings.TrimSpace(in.Action)); v != "" {
		where = append(where, "`action` = ?")
		args = append(args, v)
	}
	if in.OnlyTimeout {
		where = append(where, "`is_timeout` = 1")
	}
	if in.VerifyStatus > 0 {
		where = append(where, "`verify_status` = ?")
		args = append(args, in.VerifyStatus)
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

	table := "`t_channel_payin_log`"
	if bizType == 2 {
		table = "`t_channel_payout_log`"
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM "+table+whereSQL, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count channel trade logs failed: %v", err)
	}
	if total == 0 {
		return &pb.ListChannelTradeLogsResp{Total: 0}, nil
	}

	const cols = "`id`,`trace_id`,`order_no`,`merchant_id`,`channel_order_no`,`channel_code`,`account_code`,`method_code`,`currency`," +
		"`action`,`trigger_type`,`operator_id`,`source_ip`,`verify_status`,`http_status`,`consume_ms`,`t1_at`,`t2_at`,`t3_at`,`t4_at`," +
		"`pre_ms`,`upstream_ms`,`post_ms`,`total_ms`,`is_timeout`,`req_headers`,`req_payload`,`resp_payload`,`raw_code`,`std_code`,`error_msg`,`created_at`"
	q := "SELECT " + cols + " FROM " + table + whereSQL + " ORDER BY `id` DESC LIMIT ? OFFSET ?"
	queryArgs := append(append([]any(nil), args...), pageSize, offset)

	items := make([]*pb.ChannelTradeLogInfo, 0, pageSize)
	if bizType == 1 {
		var rows []model.TChannelPayinLog
		if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, queryArgs...); err != nil {
			return nil, status.Errorf(codes.Internal, "query payin logs failed: %v", err)
		}
		for _, r := range rows {
			items = append(items, &pb.ChannelTradeLogInfo{
				Id:             uint64(r.Id),
				BizType:        1,
				TraceId:        r.TraceId,
				OrderNo:        r.OrderNo,
				MerchantId:     uint64(r.MerchantId),
				ChannelOrderNo: r.ChannelOrderNo,
				ChannelCode:    r.ChannelCode,
				AccountCode:    r.AccountCode,
				MethodCode:     r.MethodCode,
				Currency:       r.Currency,
				Action:         r.Action,
				TriggerType:    int32(r.TriggerType),
				SourceIp:       r.SourceIp,
				VerifyStatus:   int32(r.VerifyStatus),
				HttpStatus:     r.HttpStatus,
				PreMs:          r.PreMs,
				UpstreamMs:     r.UpstreamMs,
				PostMs:         r.PostMs,
				TotalMs:        r.TotalMs,
				IsTimeout:      r.IsTimeout == 1,
				ReqHeaders:     r.ReqHeaders.String,
				ReqPayload:     r.ReqPayload.String,
				RespPayload:    r.RespPayload.String,
				RawCode:        r.RawCode,
				StdCode:        r.StdCode,
				ErrorMsg:       r.ErrorMsg,
				CreatedAt:      r.CreatedAt.UTC().Format(time.RFC3339),
				T1At:           formatNullTimeNano(r.T1At),
				T2At:           formatNullTimeNano(r.T2At),
				T3At:           formatNullTimeNano(r.T3At),
				T4At:           formatNullTimeNano(r.T4At),
			})
		}
	} else {
		var rows []model.TChannelPayoutLog
		if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, queryArgs...); err != nil {
			return nil, status.Errorf(codes.Internal, "query payout logs failed: %v", err)
		}
		for _, r := range rows {
			items = append(items, &pb.ChannelTradeLogInfo{
				Id:             uint64(r.Id),
				BizType:        2,
				TraceId:        r.TraceId,
				OrderNo:        r.OrderNo,
				MerchantId:     uint64(r.MerchantId),
				ChannelOrderNo: r.ChannelOrderNo,
				ChannelCode:    r.ChannelCode,
				AccountCode:    r.AccountCode,
				MethodCode:     r.MethodCode,
				Currency:       r.Currency,
				Action:         r.Action,
				TriggerType:    int32(r.TriggerType),
				SourceIp:       r.SourceIp,
				VerifyStatus:   int32(r.VerifyStatus),
				HttpStatus:     r.HttpStatus,
				PreMs:          r.PreMs,
				UpstreamMs:     r.UpstreamMs,
				PostMs:         r.PostMs,
				TotalMs:        r.TotalMs,
				IsTimeout:      r.IsTimeout == 1,
				ReqHeaders:     r.ReqHeaders.String,
				ReqPayload:     r.ReqPayload.String,
				RespPayload:    r.RespPayload.String,
				RawCode:        r.RawCode,
				StdCode:        r.StdCode,
				ErrorMsg:       r.ErrorMsg,
				CreatedAt:      r.CreatedAt.UTC().Format(time.RFC3339),
				T1At:           formatNullTimeNano(r.T1At),
				T2At:           formatNullTimeNano(r.T2At),
				T3At:           formatNullTimeNano(r.T3At),
				T4At:           formatNullTimeNano(r.T4At),
			})
		}
	}

	return &pb.ListChannelTradeLogsResp{Total: total, Items: items}, nil
}

func formatNullTimeNano(nt sql.NullTime) string {
	if !nt.Valid || nt.Time.IsZero() {
		return ""
	}
	return nt.Time.UTC().Format(time.RFC3339Nano)
}

// parseFlexibleTime 解析后台查询传入的 RFC3339 或 YYYY-MM-DD HH:mm:ss / YYYY-MM-DD 格式时间（统一转为 UTC）。
func parseFlexibleTime(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, status.Errorf(codes.InvalidArgument, "unsupported time format %q", raw)
}
