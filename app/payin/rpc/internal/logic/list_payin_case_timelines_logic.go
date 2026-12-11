package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
)

// ListPayinCaseTimelinesLogic 按案件类型/案件单号/原订单号分页查询售后与拒付时间轴轨迹。
type ListPayinCaseTimelinesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPayinCaseTimelinesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinCaseTimelinesLogic {
	return &ListPayinCaseTimelinesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListPayinCaseTimelinesLogic) ListPayinCaseTimelines(in *pb.ListPayinCaseTimelinesReq) (*pb.ListPayinCaseTimelinesResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	where := []string{"1=1"}
	args := make([]any, 0, 6)
	if in.CaseType > 0 {
		where = append(where, "`case_type` = ?")
		args = append(args, in.CaseType)
	}
	if s := strings.TrimSpace(in.CaseNo); s != "" {
		where = append(where, "`case_no` = ?")
		args = append(args, s)
	}
	if s := strings.TrimSpace(in.OrderNo); s != "" {
		where = append(where, "`order_no` = ?")
		args = append(args, s)
	}

	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(*) FROM `t_payin_case_timeline` WHERE "+whereSQL, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count case timelines: %v", err)
	}
	if total == 0 {
		return &pb.ListPayinCaseTimelinesResp{}, nil
	}

	query := "SELECT `id`,`case_type`,`case_no`,`order_no`,`merchant_id`,`action`,`before_status`,`after_status`,`trigger_source`,`operator_id`,`detail`,`created_at` FROM `t_payin_case_timeline` WHERE " + whereSQL + " ORDER BY `id` DESC LIMIT ? OFFSET ?"
	queryArgs := append(append([]any(nil), args...), pageSize, (page-1)*pageSize)

	var rows []model.TPayinCaseTimeline
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, queryArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list case timelines: %v", err)
	}

	items := make([]*pb.PayinCaseTimelineInfo, 0, len(rows))
	for i := range rows {
		items = append(items, timelineToPB(&rows[i]))
	}
	return &pb.ListPayinCaseTimelinesResp{
		Total: total,
		Items: items,
	}, nil
}
