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

// ListMessageTasksLogic 分页查询 IM 告警与交互消息投递记录。
type ListMessageTasksLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListMessageTasksLogic 创建 IM 投递记录查询处理器。
func NewListMessageTasksLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListMessageTasksLogic {
	return &ListMessageTasksLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListMessageTasks 分页查询 t_im_message_task。
func (l *ListMessageTasksLogic) ListMessageTasks(in *pb.ListMessageTasksReq) (*pb.ListMessageTasksResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	var conds []string
	var args []any
	if in.GroupId > 0 {
		conds = append(conds, "`group_id` = ?")
		args = append(args, in.GroupId)
	}
	if ref := strings.TrimSpace(in.BizRefNo); ref != "" {
		conds = append(conds, "`biz_ref_no` = ?")
		args = append(args, ref)
	}
	if sc := strings.TrimSpace(in.SceneCode); sc != "" {
		conds = append(conds, "`scene_code` = ?")
		args = append(args, sc)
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
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_im_message_task` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count im message tasks: %v", err)
	}
	if total == 0 {
		return &pb.ListMessageTasksResp{Total: 0}, nil
	}
	query := fmt.Sprintf("SELECT `id`,`msg_no`,`idempotency_key`,`scene_code`,`severity`,`group_id`,`im_platform`,`external_chat_id`,`biz_ref_no`,`title`,`content`,`status`,`retry_count`,`next_retry_at`,`external_msg_id`,`last_error`,`sent_at`,`created_at`,`updated_at` FROM `t_im_message_task` %s ORDER BY `id` DESC LIMIT ? OFFSET ?", where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	var rows []model.TImMessageTask
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list im message tasks: %v", err)
	}
	items := make([]*pb.IMMessageTaskInfo, 0, len(rows))
	for _, r := range rows {
		sentAt := ""
		if r.SentAt.Valid {
			sentAt = r.SentAt.Time.UTC().Format(time.RFC3339)
		}
		items = append(items, &pb.IMMessageTaskInfo{
			Id:             uint64(r.Id),
			MsgNo:          r.MsgNo,
			SceneCode:      r.SceneCode,
			Severity:       int32(r.Severity),
			GroupId:        uint64(r.GroupId),
			BizRefNo:       r.BizRefNo,
			Title:          r.Title,
			Content:        r.Content.String,
			Status:         int32(r.Status),
			LastError:      r.LastError,
			CreatedAt:      r.CreatedAt.UTC().Format(time.RFC3339),
			ImPlatform:     int32(r.ImPlatform),
			ExternalChatId: r.ExternalChatId,
			RetryCount:     uint32(r.RetryCount),
			SentAt:         sentAt,
		})
	}
	return &pb.ListMessageTasksResp{Total: total, Items: items}, nil
}
