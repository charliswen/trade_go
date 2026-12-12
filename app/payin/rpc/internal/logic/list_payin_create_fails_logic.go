package logic

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
)

// ListPayinCreateFailsLogic 分页检索代收下单创建失败排查记录。
type ListPayinCreateFailsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayinCreateFailsLogic 创建下单失败排查查询处理器。
func NewListPayinCreateFailsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayinCreateFailsLogic {
	return &ListPayinCreateFailsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayinCreateFails 按独立失败编号、商户、商户单号、通道、阶段、错误码、跟进状态与时间区间分页查询 t_payin_create_fail。
func (l *ListPayinCreateFailsLogic) ListPayinCreateFails(in *pb.ListPayinCreateFailsReq) (*pb.ListPayinCreateFailsResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	var conds []string
	var args []any
	if fn := strings.TrimSpace(in.FailNo); fn != "" {
		conds = append(conds, "`fail_no` = ?")
		args = append(args, fn)
	}
	if in.MerchantId > 0 {
		conds = append(conds, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	if mo := strings.TrimSpace(in.MerchantOrderNo); mo != "" {
		conds = append(conds, "`merchant_order_no` = ?")
		args = append(args, mo)
	}
	if ch := strings.TrimSpace(in.ChannelCode); ch != "" {
		conds = append(conds, "`channel_code` = ?")
		args = append(args, ch)
	}
	if in.FailStage > 0 {
		conds = append(conds, "`fail_stage` = ?")
		args = append(args, in.FailStage)
	}
	if ec := strings.TrimSpace(in.StdErrorCode); ec != "" {
		conds = append(conds, "`std_error_code` = ?")
		args = append(args, ec)
	}
	if in.HasHandleStatus {
		conds = append(conds, "`handle_status` = ?")
		args = append(args, in.HandleStatus)
	}
	if st, ok := parseQueryTime(in.StartTime); ok {
		conds = append(conds, "`created_at` >= ?")
		args = append(args, st)
	}
	if et, ok := parseQueryTime(in.EndTime); ok {
		conds = append(conds, "`created_at` <= ?")
		args = append(args, et)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_payin_create_fail` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count payin create fails: %v", err)
	}
	if total == 0 {
		return &pb.ListPayinCreateFailsResp{Total: 0}, nil
	}

	cols := "`id`,`fail_no`,`idempotent_key`,`merchant_id`,`merchant_no`,`merchant_order_no`,`order_no`,`method_code`,`currency`,`amount`,`has_valid_amount`,`channel_code`,`fail_stage`,`std_error_code`,`raw_error_code`,`fail_reason`,`req_snapshot`,`route_snapshot`,`upstream_resp`,`handle_status`,`handle_remark`,`handler_id`,`handled_at`,`created_at`,`updated_at`"
	query := fmt.Sprintf("SELECT %s FROM `t_payin_create_fail` %s ORDER BY `id` DESC LIMIT ? OFFSET ?", cols, where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)

	var rows []model.TPayinCreateFail
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list payin create fails: %v", err)
	}

	items := make([]*pb.PayinCreateFailInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.PayinCreateFailInfo{
			Id:              uint64(r.Id),
			FailNo:          r.FailNo,
			MerchantId:      uint64(r.MerchantId),
			MerchantNo:      r.MerchantNo,
			MerchantOrderNo: r.MerchantOrderNo,
			OrderNo:         r.OrderNo,
			MethodCode:      r.MethodCode,
			Currency:        r.Currency,
			Amount:          r.Amount.String(),
			ChannelCode:     r.ChannelCode,
			FailStage:       int32(r.FailStage),
			StdErrorCode:    r.StdErrorCode,
			RawErrorCode:    r.RawErrorCode,
			FailReason:      r.FailReason,
			HandleStatus:    int32(r.HandleStatus),
			CreatedAt:       r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListPayinCreateFailsResp{Total: total, Items: items}, nil
}
