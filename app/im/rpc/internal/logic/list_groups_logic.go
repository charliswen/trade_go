package logic

import (
	"context"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/im/model"
	"trade_go/app/im/rpc/internal/svc"
	"trade_go/app/im/rpc/pb"
)

// ListGroupsLogic 分页查询运营告警群与商户专属服务群列表。
type ListGroupsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListGroupsLogic 创建 IM 群列表查询处理器。
func NewListGroupsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListGroupsLogic {
	return &ListGroupsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListGroups 分页查询 t_im_group。
func (l *ListGroupsLogic) ListGroups(in *pb.ListGroupsReq) (*pb.ListGroupsResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	var conds []string
	var args []any
	if in.GroupType > 0 {
		conds = append(conds, "`group_type` = ?")
		args = append(args, in.GroupType)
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
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_im_group` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count im groups: %v", err)
	}
	if total == 0 {
		return &pb.ListGroupsResp{Total: 0}, nil
	}
	query := fmt.Sprintf("SELECT `id`,`group_code`,`group_name`,`group_type`,`im_platform`,`bot_id`,`external_chat_id`,`merchant_id`,`channel_code`,`locale`,`subscribed_scenes`,`enable_balance_query`,`enable_order_query`,`enable_success_rate`,`enable_fail_reason`,`enable_payout_confirm`,`enable_deposit_cmd`,`authorized_users`,`status`,`remark`,`updated_by`,`created_at`,`updated_at` FROM `t_im_group` %s ORDER BY `id` DESC LIMIT ? OFFSET ?", where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	var rows []model.TImGroup
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list im groups: %v", err)
	}
	items := make([]*pb.IMGroupInfo, 0, len(rows))
	for i := range rows {
		items = append(items, groupToPB(&rows[i]))
	}
	return &pb.ListGroupsResp{Total: total, Items: items}, nil
}
