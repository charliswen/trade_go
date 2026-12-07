package logic

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/im/model"
	"trade_go/app/im/rpc/internal/svc"
	"trade_go/app/im/rpc/pb"
)

// ListCommandLogsLogic 分页查询 IM 群双向指令与代付群审批审计日志。
type ListCommandLogsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListCommandLogsLogic 创建 IM 指令审计查询处理器。
func NewListCommandLogsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCommandLogsLogic {
	return &ListCommandLogsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListCommandLogs 分页查询 t_im_command_log。
func (l *ListCommandLogsLogic) ListCommandLogs(in *pb.ListCommandLogsReq) (*pb.ListCommandLogsResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	var conds []string
	var args []any
	if in.GroupId > 0 {
		conds = append(conds, "`group_id` = ?")
		args = append(args, in.GroupId)
	}
	if in.MerchantId > 0 {
		conds = append(conds, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	if ct := strings.ToUpper(strings.TrimSpace(in.CommandType)); ct != "" {
		conds = append(conds, "`command_type` = ?")
		args = append(args, ct)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_im_command_log` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count im command logs: %v", err)
	}
	if total == 0 {
		return &pb.ListCommandLogsResp{Total: 0}, nil
	}
	query := fmt.Sprintf("SELECT `id`,`cmd_no`,`im_platform`,`group_id`,`external_chat_id`,`external_msg_id`,`sender_user_id`,`sender_username`,`command_type`,`merchant_id`,`biz_ref_no`,`raw_text`,`exec_status`,`reply_summary`,`trace_id`,`created_at` FROM `t_im_command_log` %s ORDER BY `id` DESC LIMIT ? OFFSET ?", where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	var rows []model.TImCommandLog
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list im command logs: %v", err)
	}
	items := make([]*pb.IMCommandLogInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.IMCommandLogInfo{
			Id:             uint64(r.Id),
			CmdNo:          r.CmdNo,
			ImPlatform:     int32(r.ImPlatform),
			GroupId:        uint64(r.GroupId),
			SenderUsername: r.SenderUsername,
			CommandType:    r.CommandType,
			MerchantId:     uint64(r.MerchantId),
			BizRefNo:       r.BizRefNo,
			ExecStatus:     int32(r.ExecStatus),
			ReplySummary:   r.ReplySummary,
			CreatedAt:      r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListCommandLogsResp{Total: total, Items: items}, nil
}
