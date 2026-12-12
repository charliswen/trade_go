package logic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	chpb "trade_go/app/channel/rpc/pb"
	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/app/payout/statemachine"
)

// CancelPayoutOrderLogic 负责安全取消代付订单并解冻商户资金：
//   - 尚未派发上游（PENDING_CONFIRM / QUEUED）：若存在待审批二次确认单则同步关闭，随后取消并解冻；
//   - 已派发上游（PROCESSING / UNCLAIMED）：必须先调用 channel-rpc.CancelPayout 获得上游明确 Cancelled=true 后才可取消与解冻，
//     绝不允许绕过上游确认直接解冻退钱！
type CancelPayoutOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCancelPayoutOrderLogic 创建代付取消处理器。
func NewCancelPayoutOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CancelPayoutOrderLogic {
	return &CancelPayoutOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CancelPayoutOrder 执行受保护的代付撤单与资金解冻。
func (l *CancelPayoutOrderLogic) CancelPayoutOrder(in *pb.CancelPayoutOrderReq) (*pb.CancelPayoutOrderResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	if orderNo == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no is required")
	}
	order, err := l.svcCtx.OrderModel.FindOneByOrderNoFresh(l.ctx, orderNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout order not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout order: %v", err)
	}

	cur := int32(order.Status)
	if cur == statemachine.OrderStatusCanceled {
		return &pb.CancelPayoutOrderResp{
			Canceled:        false,
			CurrentStatus:   cur,
			LedgerJournalNo: order.LedgerJournalNo,
		}, nil
	}
	if statemachine.IsOrderTerminal(cur) {
		return nil, status.Errorf(codes.FailedPrecondition, "cannot cancel terminal payout order in status %d", cur)
	}

	// 派发请求可能已经在上游受理，结果未知期间先查单，避免撤单与派发并行而提前解冻。
	if cur == statemachine.OrderStatusFreezePending || (cur == statemachine.OrderStatusProcessing && order.ChannelOrderNo == "") {
		return nil, status.Error(codes.FailedPrecondition, "payout freeze or submission result is pending")
	}
	if cur == statemachine.OrderStatusQueued {
		var ready bool
		if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &ready, "SELECT dispatch_ready FROM t_payout_order WHERE id=?", order.Id); err != nil {
			return nil, status.Errorf(codes.Unavailable, "check payout dispatch state: %v", err)
		}
		if !ready {
			return nil, status.Error(codes.FailedPrecondition, "payout submission result is pending")
		}
	}

	reason := firstNonEmpty(strings.TrimSpace(in.Reason), "payout canceled by operator")

	// 若订单尚处于待二次确认（PENDING_CONFIRM），必须先 CAS 关闭关联的 t_payout_confirm 确认单，
	// 防止并发审批放行或残留悬空待确认单。
	if cur == statemachine.OrderStatusPendingConfirm && l.svcCtx.ConfirmModel != nil {
		if cf, cfErr := l.svcCtx.ConfirmModel.FindOneByOrderNo(l.ctx, order.OrderNo); cfErr == nil && cf != nil && int32(cf.Status) == statemachine.ConfirmStatusPending {
			now := time.Now().UTC().Truncate(time.Second)
			closedCF := *cf
			closedCF.Status = int64(statemachine.ConfirmStatusRejected)
			closedCF.ConfirmChannel = 1
			closedCF.ConfirmedBy = fmt.Sprintf("operator:%d", in.OperatorId)
			closedCF.ConfirmedAt = sql.NullTime{Time: now, Valid: true}
			closedCF.RejectReason = truncateStr("order canceled: "+reason, 500)
			won, casErr := l.svcCtx.ConfirmModel.UpdateStatusCAS(l.ctx, &closedCF, int64(statemachine.ConfirmStatusPending))
			if casErr != nil {
				return nil, status.Errorf(codes.Internal, "close pending confirm record: %v", casErr)
			}
			if !won {
				// 并发下已被审批通过或拒绝，重查最新订单状态重新判断，绝不绕过上游撤单校验
				latest, findErr := l.svcCtx.OrderModel.FindOneByOrderNoFresh(l.ctx, orderNo)
				if findErr != nil {
					return nil, status.Errorf(codes.Internal, "reload payout order after confirm race: %v", findErr)
				}
				order = latest
				cur = int32(order.Status)
				if cur == statemachine.OrderStatusCanceled {
					return &pb.CancelPayoutOrderResp{
						Canceled:        false,
						CurrentStatus:   cur,
						LedgerJournalNo: order.LedgerJournalNo,
					}, nil
				}
				if statemachine.IsOrderTerminal(cur) {
					return nil, status.Errorf(codes.FailedPrecondition, "cannot cancel terminal payout order in status %d", cur)
				}
			}
		}
	}

	var chLogID uint64
	if cur == statemachine.OrderStatusProcessing || cur == statemachine.OrderStatusUnclaimed {
		cResp, cErr := l.svcCtx.ChannelRpc.CancelPayout(l.ctx, &chpb.CancelPayoutReq{
			TraceId:        strings.TrimSpace(in.TraceId),
			OrderNo:        order.OrderNo,
			ChannelOrderNo: order.ChannelOrderNo,
			ChannelCode:    order.ChannelCode,
			AccountCode:    order.AccountCode,
			Currency:       order.Currency,
			Reason:         reason,
			OperatorId:     in.OperatorId,
			ClaimToken:     order.DrawToken,
		})
		if cErr != nil {
			return nil, status.Errorf(codes.Unavailable, "channel CancelPayout failed (funds remain frozen): %v", cErr)
		}
		if !cResp.Cancelled {
			return nil, status.Errorf(codes.FailedPrecondition, "upstream refused cancel payout: %s", firstNonEmpty(cResp.RawMessage, cResp.StandardStatus))
		}
		chLogID = cResp.ChannelLogId
	}

	transitioned, newStatus, err := applyPayoutTransition(l.ctx, l.svcCtx, order, payoutTransitionInput{
		TraceID:        strings.TrimSpace(in.TraceId),
		EventType:      statemachine.EventManualClose,
		OperatorType:   3,
		OperatorID:     in.OperatorId,
		ChannelOrderNo: order.ChannelOrderNo,
		StandardStatus: "CANCELED",
		ChannelLogID:   chLogID,
		StdErrorCode:   "PAYOUT_CANCELED",
		FailReason:     reason,
	})
	if err != nil {
		return nil, err
	}
	return &pb.CancelPayoutOrderResp{
		Canceled:        transitioned,
		CurrentStatus:   newStatus,
		LedgerJournalNo: order.LedgerJournalNo,
	}, nil
}
