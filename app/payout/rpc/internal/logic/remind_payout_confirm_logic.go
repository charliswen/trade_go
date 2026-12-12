package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/app/payout/statemachine"
)

// RemindPayoutConfirmLogic 处理运营手动催办待二次确认的代付订单。
type RemindPayoutConfirmLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewRemindPayoutConfirmLogic 创建二次确认手动催办处理器。
func NewRemindPayoutConfirmLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RemindPayoutConfirmLogic {
	return &RemindPayoutConfirmLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// RemindPayoutConfirm 校验确认单仍处于待确认态，递增催办次数、刷新催办时间并写入 Outbox 告警通知。
func (l *RemindPayoutConfirmLogic) RemindPayoutConfirm(in *pb.RemindPayoutConfirmReq) (*pb.RemindPayoutConfirmResp, error) {
	confirmNo := strings.TrimSpace(in.ConfirmNo)
	if confirmNo == "" {
		return nil, status.Error(codes.InvalidArgument, "confirm_no is required")
	}
	cf, err := l.svcCtx.ConfirmModel.FindOneByConfirmNo(l.ctx, confirmNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout confirm not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout confirm: %v", err)
	}
	if int32(cf.Status) != statemachine.ConfirmStatusPending {
		return nil, status.Errorf(codes.FailedPrecondition, "only pending confirm can be reminded, current status=%d", cf.Status)
	}

	now := time.Now().UTC().Truncate(time.Second)
	cf.RemindCount++
	cf.LastRemindedAt = sql.NullTime{Time: now, Valid: true}
	if err := l.svcCtx.ConfirmModel.Update(l.ctx, cf); err != nil {
		return nil, status.Errorf(codes.Internal, "update payout confirm remind count: %v", err)
	}

	writePayoutOutbox(l.ctx, l.svcCtx, "trade.payout.confirm_reminded", cf.ConfirmNo, map[string]any{
		"confirm_no":        cf.ConfirmNo,
		"order_no":          cf.OrderNo,
		"merchant_id":       cf.MerchantId,
		"merchant_no":       cf.MerchantNo,
		"currency":          cf.Currency,
		"amount":            cf.Amount.String(),
		"confirm_reason":    cf.ConfirmReason,
		"allowed_approvers": cf.AllowedApprovers,
		"remind_count":      cf.RemindCount,
		"trigger":           "manual",
		"operator_id":       in.OperatorId,
		"note":              strings.TrimSpace(in.Note),
		"trace_id":          strings.TrimSpace(in.TraceId),
		"reminded_at":       now.Format(time.RFC3339),
	})

	return &pb.RemindPayoutConfirmResp{Confirm: payoutConfirmToPB(cf)}, nil
}

// payoutConfirmToPB 将 t_payout_confirm 转换为标准 Protobuf 视图（含催办次数与最近催办时间）。
func payoutConfirmToPB(r *model.TPayoutConfirm) *pb.PayoutConfirmInfo {
	if r == nil {
		return nil
	}
	exp := ""
	if r.ExpireAt.Valid {
		exp = r.ExpireAt.Time.UTC().Format(time.RFC3339)
	}
	lastRem := ""
	if r.LastRemindedAt.Valid {
		lastRem = r.LastRemindedAt.Time.UTC().Format(time.RFC3339)
	}
	return &pb.PayoutConfirmInfo{
		Id:             uint64(r.Id),
		ConfirmNo:      r.ConfirmNo,
		OrderNo:        r.OrderNo,
		MerchantId:     uint64(r.MerchantId),
		MerchantNo:     r.MerchantNo,
		Currency:       r.Currency,
		Amount:         r.Amount.String(),
		ConfirmReason:  int32(r.ConfirmReason),
		Status:         int32(r.Status),
		ConfirmedBy:    r.ConfirmedBy,
		RejectReason:   r.RejectReason,
		ExpireAt:       exp,
		CreatedAt:      r.CreatedAt.UTC().Format(time.RFC3339),
		RemindCount:    int32(r.RemindCount),
		LastRemindedAt: lastRem,
	}
}
