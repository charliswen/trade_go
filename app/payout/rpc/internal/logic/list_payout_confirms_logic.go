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

// ListPayoutConfirmsLogic 分页查询代付大额/突发二次确认审批队列。
type ListPayoutConfirmsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListPayoutConfirmsLogic 创建代付二次确认查询处理器。
func NewListPayoutConfirmsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPayoutConfirmsLogic {
	return &ListPayoutConfirmsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPayoutConfirms 分页查询 t_payout_confirm。
func (l *ListPayoutConfirmsLogic) ListPayoutConfirms(in *pb.ListPayoutConfirmsReq) (*pb.ListPayoutConfirmsResp, error) {
	page, pageSize := normalizePage(in.Page, in.PageSize)

	var conds []string
	var args []any
	if in.MerchantId > 0 {
		conds = append(conds, "`merchant_id` = ?")
		args = append(args, in.MerchantId)
	}
	if orderNo := strings.TrimSpace(in.OrderNo); orderNo != "" {
		conds = append(conds, "`order_no` = ?")
		args = append(args, orderNo)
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
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &total, "SELECT COUNT(1) FROM `t_payout_confirm` "+where, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "count payout confirms: %v", err)
	}
	if total == 0 {
		return &pb.ListPayoutConfirmsResp{Total: 0}, nil
	}
	query := fmt.Sprintf("SELECT `id`,`confirm_no`,`order_no`,`merchant_id`,`merchant_no`,`currency`,`amount`,`confirm_reason`,`allowed_approvers`,`status`,`remind_count`,`last_reminded_at`,`expire_at`,`confirm_channel`,`confirmed_by`,`confirmed_at`,`reject_reason`,`created_at`,`updated_at` FROM `t_payout_confirm` %s ORDER BY `id` DESC LIMIT ? OFFSET ?", where)
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	var rows []model.TPayoutConfirm
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, query, listArgs...); err != nil {
		return nil, status.Errorf(codes.Internal, "list payout confirms: %v", err)
	}
	items := make([]*pb.PayoutConfirmInfo, 0, len(rows))
	for _, r := range rows {
		exp := ""
		if r.ExpireAt.Valid {
			exp = r.ExpireAt.Time.UTC().Format(time.RFC3339)
		}
		items = append(items, &pb.PayoutConfirmInfo{
			Id:            uint64(r.Id),
			ConfirmNo:     r.ConfirmNo,
			OrderNo:       r.OrderNo,
			MerchantId:    uint64(r.MerchantId),
			MerchantNo:    r.MerchantNo,
			Currency:      r.Currency,
			Amount:        r.Amount.String(),
			ConfirmReason: int32(r.ConfirmReason),
			Status:        int32(r.Status),
			ConfirmedBy:   r.ConfirmedBy,
			RejectReason:  r.RejectReason,
			ExpireAt:      exp,
			CreatedAt:     r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return &pb.ListPayoutConfirmsResp{Total: total, Items: items}, nil
}
