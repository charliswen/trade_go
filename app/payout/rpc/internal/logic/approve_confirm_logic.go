package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/app/payout/statemachine"
)

// ApproveConfirmLogic 处理大额/突发代付的运营二次确认审批（通过则推进排队并派发上游；拒绝则解冻退回商户资金）。
type ApproveConfirmLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewApproveConfirmLogic 创建代付二次确认审批处理器。
func NewApproveConfirmLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ApproveConfirmLogic {
	return &ApproveConfirmLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ApproveConfirm 原子审批 t_payout_confirm 并驱动对应代付订单出款或解冻取消。
func (l *ApproveConfirmLogic) ApproveConfirm(in *pb.ApproveConfirmReq) (*pb.ApproveConfirmResp, error) {
	confirmNo := strings.TrimSpace(in.ConfirmNo)
	orderNo := strings.TrimSpace(in.OrderNo)
	if confirmNo == "" && orderNo == "" {
		return nil, status.Error(codes.InvalidArgument, "confirm_no or order_no is required")
	}

	srcCh := int64(in.SourceChannel)
	if srcCh <= 0 {
		srcCh = 1
	}
	// PCI DSS [P0-0] 红线：生产模式（pro）严禁通过 Telegram/Lark 等公网 IM 审批放行资金，仅允许运营后台（source_channel=1）操作
	if strings.EqualFold(strings.TrimSpace(l.svcCtx.Config.Mode), "pro") && srcCh != 1 {
		return nil, status.Error(codes.PermissionDenied, "non-admin confirmation channel is disabled in pro mode (PCI DSS policy)")
	}

	var (
		cf  *model.TPayoutConfirm
		err error
	)
	if confirmNo != "" {
		cf, err = l.svcCtx.ConfirmModel.FindOneByConfirmNo(l.ctx, confirmNo)
	} else {
		cf, err = l.svcCtx.ConfirmModel.FindOneByOrderNo(l.ctx, orderNo)
	}
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout confirm record not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout confirm: %v", err)
	}

	order, err := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, cf.OrderNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "query payout order for confirm: %v", err)
	}

	// 已审批过则幂等返回当前状态
	if int32(cf.Status) != statemachine.ConfirmStatusPending {
		return &pb.ApproveConfirmResp{
			ConfirmStatus: int32(cf.Status),
			OrderStatus:   int32(order.Status),
		}, nil
	}

	// 1. 审批人白名单强校验（配置了 allowed_approvers 时仅白名单内运营/财务人员可审批或拒绝）
	confirmedBy := strings.TrimSpace(in.ConfirmedBy)
	if !statemachine.IsAllowedApprover(cf.AllowedApprovers, confirmedBy, in.OperatorId) {
		return nil, status.Errorf(codes.PermissionDenied, "approver %q (operator_id=%d) is not in allowed_approvers", confirmedBy, in.OperatorId)
	}

	now := time.Now().UTC().Truncate(time.Second)

	// 2. 超时校验：已超过 expire_at 时禁止人工放行出款，原子转入 TIMEOUT 并解冻退回商户资金
	if statemachine.IsConfirmExpired(cf.ExpireAt.Time, cf.ExpireAt.Valid, now) {
		expiredCF := *cf
		expiredCF.Status = int64(statemachine.ConfirmStatusTimeout)
		expiredCF.ConfirmChannel = srcCh
		expiredCF.ConfirmedBy = confirmedBy
		expiredCF.ConfirmedAt = sql.NullTime{Time: now, Valid: true}
		expiredCF.RejectReason = "confirm expired before review"
		won, casErr := l.svcCtx.ConfirmModel.UpdateStatusCAS(l.ctx, &expiredCF, int64(statemachine.ConfirmStatusPending))
		if casErr != nil {
			return nil, status.Errorf(codes.Internal, "expire confirm record: %v", casErr)
		}
		if won {
			_, curStatus, cancelErr := applyPayoutTransition(l.ctx, l.svcCtx, order, payoutTransitionInput{
				TraceID:        strings.TrimSpace(in.TraceId),
				EventType:      statemachine.EventConfirmReview,
				OperatorType:   3,
				OperatorID:     in.OperatorId,
				StandardStatus: "CANCELED",
				StdErrorCode:   "CONFIRM_TIMEOUT",
				FailReason:     expiredCF.RejectReason,
			})
			if cancelErr != nil {
				return nil, cancelErr
			}
			if in.Approved {
				return nil, status.Error(codes.FailedPrecondition, "payout confirm record has expired and order was canceled")
			}
			return &pb.ApproveConfirmResp{
				ConfirmStatus: int32(statemachine.ConfirmStatusTimeout),
				OrderStatus:   curStatus,
			}, nil
		}
		// 并发下已被其他协程推进，回读最新状态返回
		if latestCF, rErr := l.svcCtx.ConfirmModel.FindOne(l.ctx, cf.Id); rErr == nil && latestCF != nil {
			cf = latestCF
		}
		if latestOrd, oErr := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, cf.OrderNo); oErr == nil && latestOrd != nil {
			order = latestOrd
		}
		if in.Approved {
			return nil, status.Error(codes.FailedPrecondition, "payout confirm record is no longer pending")
		}
		return &pb.ApproveConfirmResp{
			ConfirmStatus: int32(cf.Status),
			OrderStatus:   int32(order.Status),
		}, nil
	}

	cf.ConfirmChannel = srcCh
	cf.ConfirmedBy = confirmedBy
	cf.ConfirmedAt = sql.NullTime{Time: now, Valid: true}

	if in.Approved {
		// 卡出款在 PCI 零明文落库策略下仅存储 6+4 脱敏号，无法延迟异步派发；若遇到已脱敏的历史/异常单，拒绝放行并安全取消解冻
		if isCardPayout(order.MethodCode, order.PayeeType, order.PayeeAccount) && isMaskedAccount(order.PayeeAccount) {
			return nil, status.Error(codes.FailedPrecondition, "card payout with masked PAN cannot be dispatched asynchronously; please cancel order and retry")
		}

		// 在单一本地事务内原子推进 t_payout_confirm(PENDING->APPROVED) 与 t_payout_order(PENDING_CONFIRM->QUEUED)，
		// 杜绝确认单已通过但订单仍滞留 PENDING_CONFIRM 的分裂状态。
		var wonBoth bool
		txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
			resCF, err := session.ExecCtx(ctx,
				"UPDATE `t_payout_confirm` SET `status`=?, `confirm_channel`=?, `confirmed_by`=?, `confirmed_at`=?, `reject_reason`=? WHERE `id`=? AND `status`=?",
				int64(statemachine.ConfirmStatusApproved), srcCh, confirmedBy, sql.NullTime{Time: now, Valid: true}, "", cf.Id, int64(statemachine.ConfirmStatusPending),
			)
			if err != nil {
				return err
			}
			affCF, _ := resCF.RowsAffected()
			if affCF != 1 {
				return nil
			}
			resOrd, err := session.ExecCtx(ctx,
				"UPDATE `t_payout_order` SET `status`=?, dispatch_ready=1 WHERE `id`=? AND `status`=?",
				int64(statemachine.OrderStatusQueued), order.Id, int64(statemachine.OrderStatusPendingConfirm),
			)
			if err != nil {
				return err
			}
			affOrd, _ := resOrd.RowsAffected()
			if affOrd != 1 {
				return status.Error(codes.FailedPrecondition, "payout order is no longer in PENDING_CONFIRM status")
			}
			wonBoth = true
			return nil
		})
		if txErr != nil {
			if _, ok := status.FromError(txErr); ok {
				return nil, txErr
			}
			return nil, status.Errorf(codes.Internal, "approve confirm transaction failed: %v", txErr)
		}
		_ = l.svcCtx.ConfirmModel.EvictCache(l.ctx, cf)
		_ = l.svcCtx.OrderModel.EvictCache(l.ctx, order)

		if !wonBoth {
			if latestCF, rErr := l.svcCtx.ConfirmModel.FindOne(l.ctx, cf.Id); rErr == nil && latestCF != nil {
				cf = latestCF
			}
			if latestOrd, oErr := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, cf.OrderNo); oErr == nil && latestOrd != nil {
				order = latestOrd
			}
			return &pb.ApproveConfirmResp{
				ConfirmStatus: int32(cf.Status),
				OrderStatus:   int32(order.Status),
			}, nil
		}

		cf.Status = int64(statemachine.ConfirmStatusApproved)
		order.Status = int64(statemachine.OrderStatusQueued)
		appendOrderLog(l.ctx, l.svcCtx, &model.TPayoutOrderLog{
			OrderNo:      order.OrderNo,
			MerchantId:   order.MerchantId,
			EventType:    int64(statemachine.EventConfirmReview),
			FromStatus:   int64(statemachine.OrderStatusPendingConfirm),
			ToStatus:     int64(statemachine.OrderStatusQueued),
			ChannelCode:  order.ChannelCode,
			OperatorType: 3,
			OperatorId:   int64(in.OperatorId),
			TraceId:      strings.TrimSpace(in.TraceId),
			ResultCode:   "APPROVED",
			Remark:       firstNonEmpty(strings.TrimSpace(in.Remark), "confirm approved by "+cf.ConfirmedBy),
		})
		if err := dispatchPayoutToChannel(l.ctx, l.svcCtx, order, nil, strings.TrimSpace(in.TraceId), 0, nil); err != nil {
			return nil, err
		}
		return &pb.ApproveConfirmResp{
			ConfirmStatus: int32(cf.Status),
			OrderStatus:   int32(order.Status),
		}, nil
	}

	// 拒绝审批：CAS 抢占确认单为 REJECTED，推进订单至 CANCELED(7) 并解冻商户冻结金额
	cf.Status = int64(statemachine.ConfirmStatusRejected)
	cf.RejectReason = truncateStr(firstNonEmpty(strings.TrimSpace(in.Remark), "confirm rejected"), 500)
	won, err := l.svcCtx.ConfirmModel.UpdateStatusCAS(l.ctx, cf, int64(statemachine.ConfirmStatusPending))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reject confirm record: %v", err)
	}
	if !won {
		if latestCF, rErr := l.svcCtx.ConfirmModel.FindOne(l.ctx, cf.Id); rErr == nil && latestCF != nil {
			cf = latestCF
		}
		if latestOrd, oErr := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, cf.OrderNo); oErr == nil && latestOrd != nil {
			order = latestOrd
		}
		return &pb.ApproveConfirmResp{
			ConfirmStatus: int32(cf.Status),
			OrderStatus:   int32(order.Status),
		}, nil
	}
	_, curStatus, err := applyPayoutTransition(l.ctx, l.svcCtx, order, payoutTransitionInput{
		TraceID:        strings.TrimSpace(in.TraceId),
		EventType:      statemachine.EventConfirmReview,
		OperatorType:   3,
		OperatorID:     in.OperatorId,
		StandardStatus: "CANCELED",
		StdErrorCode:   "CONFIRM_REJECTED",
		FailReason:     cf.RejectReason,
	})
	if err != nil {
		return nil, err
	}
	return &pb.ApproveConfirmResp{
		ConfirmStatus: int32(cf.Status),
		OrderStatus:   curStatus,
	}, nil
}
