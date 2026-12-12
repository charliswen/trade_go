package logic

import (
	"context"
	"errors"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/statemachine"
	"trade_go/pkg/mask"
	"trade_go/pkg/outbox"
)

// finishPayoutFreeze 在订单行锁下确认账务结果。同一单号始终重用同一个冻结凭证，
// RPC 结果未知时保留待冻结状态，后台接管时仍使用原单号，绝不重新建单。
func finishPayoutFreeze(ctx context.Context, svcCtx *svc.ServiceContext, order *model.TPayoutOrder, traceID string) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var confirm struct {
		Id               int64     `db:"id"`
		ConfirmNo        string    `db:"confirm_no"`
		ConfirmReason    int64     `db:"confirm_reason"`
		AllowedApprovers string    `db:"allowed_approvers"`
		RiskScore        int32     `db:"risk_score"`
		RiskEvalNo       string    `db:"risk_eval_no"`
		ExpireAt         time.Time `db:"expire_at"`
		CreatedAt        time.Time `db:"created_at"`
	}
	var rejection error
	var freezeNo string
	var changed bool
	nextStatus := statemachine.OrderStatusFreezePending
	err := svcCtx.DB.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if err := session.QueryRowCtx(ctx, &nextStatus, "SELECT status FROM t_payout_order WHERE id=? FOR UPDATE", order.Id); err != nil {
			return err
		}
		if nextStatus != statemachine.OrderStatusFreezePending {
			return session.QueryRowCtx(ctx, &freezeNo, "SELECT freeze_no FROM t_payout_order WHERE id=?", order.Id)
		}
		err := session.QueryRowCtx(ctx, &confirm, `SELECT id, confirm_no, confirm_reason, allowed_approvers, risk_score, risk_eval_no, expire_at, created_at
   FROM t_payout_confirm WHERE order_no=? AND status=0`, order.OrderNo)
		if err != nil && !errors.Is(err, sqlx.ErrNotFound) {
			return err
		}
		resp, err := svcCtx.LedgerRpc.FreezeForPayout(ctx, &ledgerpb.FreezeForPayoutReq{
			IdempotencyKey: "PAYOUT_FREEZE:" + order.OrderNo,
			OrderNo:        order.OrderNo,
			MerchantId:     uint64(order.MerchantId),
			Currency:       order.Currency,
			FreezeAmount:   order.ActualDeductAmount.String(),
			TraceId:        traceID,
		})
		if err != nil {
			switch status.Code(err) {
			case codes.FailedPrecondition, codes.InvalidArgument:
				// 账务明确拒绝才关闭订单。传输失败或超时不能推断资金未冻结。
				rejection = err
				nextStatus = statemachine.OrderStatusFailed
				if confirm.Id != 0 {
					if _, err := session.ExecCtx(ctx, "UPDATE t_payout_confirm SET status=?, reject_reason=? WHERE id=?",
						statemachine.ConfirmStatusRejected, "payout freeze rejected", confirm.Id); err != nil {
						return err
					}
				}
				_, err := session.ExecCtx(ctx, `UPDATE t_payout_order SET status=?, failed_amount=payee_receive_amount,
      std_error_code='FREEZE_REJECTED', fail_reason=?, completed_at=UTC_TIMESTAMP()
      WHERE id=?`, nextStatus, truncateStr(status.Convert(rejection).Message(), 500), order.Id)
				return err
			default:
				return status.Errorf(codes.Unavailable, "payout freeze result pending: %v", err)
			}
		}
		if resp == nil || resp.FreezeNo == "" {
			return status.Error(codes.Unavailable, "payout freeze reference missing")
		}
		freezeNo = resp.FreezeNo
		nextStatus = statemachine.OrderStatusQueued
		dispatchReady := true
		if confirm.Id != 0 {
			nextStatus = statemachine.OrderStatusPendingConfirm
			dispatchReady = false
			now := time.Now().UTC()
			expires := now.Add(confirm.ExpireAt.Sub(confirm.CreatedAt))
			if _, err := session.ExecCtx(ctx, "UPDATE t_payout_confirm SET status=?, expire_at=? WHERE id=?",
				statemachine.ConfirmStatusPending, expires, confirm.Id); err != nil {
				return err
			}
			if err := outbox.InsertSessionTx(ctx, session, svcCtx.IDGen.Next("EV"), outbox.TopicPayoutConfirmRequired, order.OrderNo, map[string]any{
				"confirm_no": confirm.ConfirmNo, "order_no": order.OrderNo, "merchant_id": order.MerchantId,
				"merchant_no": order.MerchantNo, "currency": order.Currency, "apply_amount": order.ApplyAmount.String(),
				"confirm_reason": confirm.ConfirmReason, "allowed_approvers": confirm.AllowedApprovers,
				"risk_score": confirm.RiskScore, "risk_eval_no": confirm.RiskEvalNo,
				"expire_at": expires.Format(time.RFC3339), "payee_name": order.PayeeName,
				"payee_account_masked": mask.Secret(order.PayeeAccount), "trace_id": traceID, "occurred_at": now.Format(time.RFC3339),
			}); err != nil {
				return err
			}
		}
		changed = true
		_, err = session.ExecCtx(ctx, "UPDATE t_payout_order SET status=?, freeze_no=?, dispatch_ready=? WHERE id=?",
			nextStatus, freezeNo, dispatchReady, order.Id)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return status.Errorf(codes.Unavailable, "confirm payout freeze for %s: %v", order.OrderNo, err)
	}
	order.FreezeNo = freezeNo
	order.Status = int64(nextStatus)
	// SQL 状态已提交。缓存清理单独执行，故障时仍由数据库条件控制派发。
	cacheCtx, cacheCancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cacheCancel()
	_ = svcCtx.OrderModel.EvictCache(cacheCtx, order)
	if confirm.Id != 0 {
		_ = svcCtx.ConfirmModel.EvictCache(cacheCtx, &model.TPayoutConfirm{Id: confirm.Id, ConfirmNo: confirm.ConfirmNo, OrderNo: order.OrderNo})
	}
	if changed {
		appendOrderLog(cacheCtx, svcCtx, &model.TPayoutOrderLog{
			OrderNo: order.OrderNo, MerchantId: order.MerchantId, EventType: int64(statemachine.EventCreate),
			FromStatus: int64(statemachine.OrderStatusFreezePending), ToStatus: order.Status, ChannelCode: order.ChannelCode,
			OperatorType: 1, TraceId: traceID, ResultCode: statemachine.OrderStatusName(nextStatus),
			Remark: "账务冻结结果已确认",
		})
		if order.BatchNo != "" {
			refreshPayoutBatchProgress(cacheCtx, svcCtx, order.BatchNo)
		}
	}

	if rejection != nil {
		return rejection
	}
	return nil
}

func recoverPayoutFreezes(ctx context.Context, svcCtx *svc.ServiceContext, batchSize int) {
	if svcCtx.LedgerRpc == nil {
		return
	}
	var ids []int64
	err := svcCtx.DB.QueryRowsCtx(ctx, &ids, `SELECT id FROM t_payout_order
  WHERE status=? AND updated_at <= UTC_TIMESTAMP() - INTERVAL 30 SECOND
  ORDER BY updated_at, id LIMIT ?`, statemachine.OrderStatusFreezePending, batchSize)
	if err != nil {
		logx.WithContext(ctx).Errorf("scan pending payout freezes: %v", err)
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		order, err := svcCtx.OrderModel.FindOne(ctx, id)
		if err != nil {
			continue
		}
		if err := finishPayoutFreeze(ctx, svcCtx, order, "recover-payout-freeze-"+order.OrderNo); err != nil {
			logx.WithContext(ctx).Errorf("recover payout freeze order_no=%s: %v", order.OrderNo, err)
			// 推迟暂时不可恢复的单据，避免占满下一批。
			_, _ = svcCtx.DB.ExecCtx(ctx, "UPDATE t_payout_order SET updated_at=UTC_TIMESTAMP() WHERE id=? AND status=?", id, statemachine.OrderStatusFreezePending)
		}
	}
}
