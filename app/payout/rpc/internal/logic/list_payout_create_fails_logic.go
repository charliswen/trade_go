package logic

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// ListPayoutCreateFailsLogic 分页检索代付下单失败排查记录。
type ListPayoutCreateFailsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutCreateFailsLogic 创建代付下单失败查询处理器。
func NewListPayoutCreateFailsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutCreateFailsLogic {
	return &ListPayoutCreateFailsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutCreateFails 分页查询 t_payout_create_fail。
func (l *ListPayoutCreateFailsLogic) ListPayoutCreateFails(in *pb.ListPayoutCreateFailsReq) (*pb.ListPayoutCreateFailsResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	var conds []string
	var args []any
	if in.MerchantId > 0 {
		conds = append(conds, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	if mo := strings.TrimSpace(in.MerchantOrderNo); mo != "" {
		conds = append(conds, "`merchant_order_no` = ?")
		args = append(args, mo)
	}
	if in.FailStage > 0 {
		conds = append(conds, "`fail_stage` = ?")
		args = append(args, in.FailStage)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	var total int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_payout_create_fail` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count payout create fails: %v", err)
	}
	if total == 0 {
		return &pb.ListPayoutCreateFailsResp{Total: 0}, nil
	}
	query := fmt.Sprintf("SELECT `id`,`fail_no`,`idempotent_key`,`merchant_id`,`merchant_no`,`merchant_order_no`,`order_no`,`method_code`,`currency`,`amount`,`has_valid_amount`,`channel_code`,`fail_stage`,`std_error_code`,`raw_error_code`,`fail_reason`,`req_snapshot`,`route_snapshot`,`upstream_resp`,`handle_status`,`handle_remark`,`handler_id`,`handled_at`,`created_at`,`updated_at` FROM `t_payout_create_fail` %s ORDER BY `id` DESC LIMIT ? OFFSET ?", where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	var rows []model.TPayoutCreateFail
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list payout create fails: %v", err)
	}
	items := make([]*pb.PayoutCreateFailInfo, 0, len(rows))
	for _, r := range rows {
		items = append(items, &pb.PayoutCreateFailInfo{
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
			CreatedAt:       r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListPayoutCreateFailsResp{Total: total, Items: items}, nil
}
