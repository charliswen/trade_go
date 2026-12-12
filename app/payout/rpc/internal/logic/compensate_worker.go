package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"

	chpb "trade_go/app/channel/rpc/pb"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/app/payout/statemachine"
)

const (
	defaultPayoutOrderSyncInterval = 60 * time.Second
	payoutSubmissionRecoveryDelay  = 60 * time.Second
)

// PayoutOrderSyncTracker 按各个 MID 配置的同步开关与间隔秒数定时轮询未终态代付订单。
type PayoutOrderSyncTracker struct {
	mu                sync.Mutex
	lastSyncByAccount map[string]time.Time
}

// NewPayoutOrderSyncTracker 创建代付订单定时同步调度跟踪器。
func NewPayoutOrderSyncTracker() *PayoutOrderSyncTracker {
	return &PayoutOrderSyncTracker{
		lastSyncByAccount: make(map[string]time.Time),
	}
}

// RunBatch 扫描启用了定时同步订单状态的 MID，对其近 72 小时内仍处于 PROCESSING/UNCLAIMED 的代付单调用 SyncPayoutOrder 推进终态。
func (t *PayoutOrderSyncTracker) RunBatch(ctx context.Context, svcCtx *svc.ServiceContext, batchSize int, now time.Time) (synced, transitioned int) {
	if svcCtx == nil || svcCtx.DB == nil || svcCtx.ChannelRpc == nil {
		return 0, 0
	}
	if batchSize <= 0 {
		batchSize = 50
	}
	listCtx, listCancel := context.WithTimeout(ctx, 3*time.Second)
	accResp, err := svcCtx.ChannelRpc.ListChannelAccounts(listCtx, &chpb.ListChannelAccountsReq{Status: 1})
	listCancel()
	if err != nil || accResp == nil {
		return 0, 0
	}

	for _, acc := range accResp.Items {
		if ctx.Err() != nil {
			return synced, transitioned
		}
		if acc == nil || !acc.GetSyncOrderEnabled() {
			continue
		}
		acctCode := strings.TrimSpace(acc.GetAccountCode())
		if acctCode == "" {
			continue
		}
		effInterval := defaultPayoutOrderSyncInterval
		if sec := acc.GetSyncOrderIntervalSec(); sec > 0 {
			effInterval = time.Duration(sec) * time.Second
		}

		t.mu.Lock()
		lastSync, ok := t.lastSyncByAccount[acctCode]
		due := !ok || now.Sub(lastSync) >= effInterval
		if due {
			t.lastSyncByAccount[acctCode] = now
		}
		t.mu.Unlock()
		if !due {
			continue
		}

		var orderNos []string
		if qErr := svcCtx.DB.QueryRowsCtx(ctx, &orderNos,
			"SELECT `order_no` FROM `t_payout_order` WHERE `account_code` = ? AND `status` IN (?, ?) AND `created_at` >= UTC_TIMESTAMP() - INTERVAL 72 HOUR ORDER BY `id` ASC LIMIT ?",
			acctCode, statemachine.OrderStatusProcessing, statemachine.OrderStatusUnclaimed, batchSize,
		); qErr != nil || len(orderNos) == 0 {
			continue
		}

		for _, orderNo := range orderNos {
			if ctx.Err() != nil {
				return synced, transitioned
			}
			callCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			resp, sErr := NewSyncPayoutOrderLogic(callCtx, svcCtx).SyncPayoutOrder(&pb.SyncPayoutOrderReq{
				TraceId:     "cron-payout-sync-" + orderNo,
				OrderNo:     orderNo,
				TriggerType: 1,
				OperatorId:  0,
			})
			cancel()
			if sErr == nil {
				synced++
				if resp != nil && resp.Transitioned {
					transitioned++
				}
			}
		}
	}
	return synced, transitioned
}

// TopicPayoutFreezeRollback 表示代付预冻结成功但本地写单失败后的异步解冻补偿 Outbox Topic。
const TopicPayoutFreezeRollback = "trade.payout.freeze_rollback_required"

// HandleFreezeRollbackOutbox 消费 trade.payout.freeze_rollback_required 补偿事件，
// 强幂等重放 ledger_rpc.SettlePayout（PAYOUT_ROLLBACK:<order_no>）解冻无主挂账资金。
func HandleFreezeRollbackOutbox(svcCtx *svc.ServiceContext) func(ctx context.Context, key string, payload []byte) error {
	return func(ctx context.Context, key string, payload []byte) error {
		if svcCtx == nil || svcCtx.LedgerRpc == nil {
			return fmt.Errorf("payout rollback compensation: ledger rpc unavailable")
		}
		var ev struct {
			OrderNo        string `json:"order_no"`
			FreezeNo       string `json:"freeze_no"`
			MerchantID     uint64 `json:"merchant_id"`
			Currency       string `json:"currency"`
			UnfreezeAmount string `json:"unfreeze_amount"`
			TraceID        string `json:"trace_id"`
		}
		if err := json.Unmarshal(payload, &ev); err != nil {
			return fmt.Errorf("decode freeze rollback payload: %w", err)
		}
		if ev.OrderNo == "" || ev.MerchantID == 0 || ev.Currency == "" || ev.UnfreezeAmount == "" {
			return fmt.Errorf("incomplete freeze rollback payload key=%s", key)
		}
		callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		_, err := svcCtx.LedgerRpc.SettlePayout(callCtx, &ledgerpb.SettlePayoutReq{
			IdempotencyKey: "PAYOUT_ROLLBACK:" + ev.OrderNo,
			OrderNo:        ev.OrderNo,
			MerchantId:     ev.MerchantID,
			Currency:       ev.Currency,
			Outcome:        "FINAL_FAIL",
			UnfreezeAmount: ev.UnfreezeAmount,
			SubSeq:         1,
			TraceId:        ev.TraceID,
		})
		return err
	}
}

// RunPayoutCompensationBatch 执行一轮代付域跨服务自愈补偿巡检：
//  1. 漏结算自愈：扫描已终态但 ledger_journal_no 为空的代付订单，幂等重放 ledger_rpc.SettlePayout；
//  2. 漏通知自愈：扫描已终态但 notify_status=0 且配置了 notify_url 的代付订单，幂等补推 notify_rpc.EnqueueWebhook；
//  3. 超时确认自动取消解冻：扫描 t_payout_confirm 中已过 expire_at 的待确认单，CAS 推进 TIMEOUT(4) 并解冻商户冻结金额。
func RunPayoutCompensationBatch(ctx context.Context, svcCtx *svc.ServiceContext, batchSize int) (settled, notified, timedOut int) {
	if svcCtx == nil || svcCtx.DB == nil {
		return 0, 0, 0
	}
	if batchSize <= 0 {
		batchSize = 50
	}

	recoverPayoutFreezes(ctx, svcCtx, batchSize)

	// 1. 补结算：终态但账务凭证号仍为空的代付订单
	if svcCtx.LedgerRpc != nil {
		var ids []int64
		if err := svcCtx.DB.QueryRowsCtx(ctx, &ids,
			"SELECT `id` FROM `t_payout_order` WHERE `status` IN (?, ?, ?, ?) AND `freeze_no` <> '' AND `ledger_journal_no` = '' ORDER BY `id` ASC LIMIT ?",
			statemachine.OrderStatusSuccess, statemachine.OrderStatusPartialSuccess,
			statemachine.OrderStatusFailed, statemachine.OrderStatusCanceled, batchSize,
		); err == nil {
			for _, id := range ids {
				if ctx.Err() != nil {
					return
				}
				order, err := svcCtx.OrderModel.FindOne(ctx, id)
				if err != nil || order == nil || strings.TrimSpace(order.LedgerJournalNo) != "" {
					continue
				}
				var settleReq *ledgerpb.SettlePayoutReq
				switch int32(order.Status) {
				case statemachine.OrderStatusSuccess:
					settleReq = &ledgerpb.SettlePayoutReq{
						IdempotencyKey: "PAYOUT_SETTLE:" + order.OrderNo,
						OrderNo:        order.OrderNo,
						MerchantId:     uint64(order.MerchantId),
						Currency:       order.Currency,
						Outcome:        "SUCCESS",
						DeductAmount:   order.ActualDeductAmount.String(),
						UnfreezeAmount: "0",
						MerchantFee:    order.MerchantFee.String(),
						SubSeq:         1,
						TraceId:        "comp-payout-ledger-" + order.OrderNo,
					}
				case statemachine.OrderStatusFailed, statemachine.OrderStatusCanceled:
					settleReq = &ledgerpb.SettlePayoutReq{
						IdempotencyKey: "PAYOUT_UNFREEZE:" + order.OrderNo,
						OrderNo:        order.OrderNo,
						MerchantId:     uint64(order.MerchantId),
						Currency:       order.Currency,
						Outcome:        "FINAL_FAIL",
						DeductAmount:   "0",
						UnfreezeAmount: order.ActualDeductAmount.String(),
						MerchantFee:    "0",
						SubSeq:         1,
						TraceId:        "comp-payout-ledger-" + order.OrderNo,
					}
				case statemachine.OrderStatusPartialSuccess:
					ps, psErr := statemachine.ComputePartialSplit(
						int32(order.DeductMode), order.ApplyAmount, order.MerchantFee, order.ActualDeductAmount, order.SuccessAmount,
					)
					if psErr != nil {
						continue
					}
					autoUnfreeze := decimal.Zero
					if order.PartialRefundMode == int64(statemachine.PartialRefundModeAuto) {
						autoUnfreeze = ps.RemainingToRef
					}
					settleReq = &ledgerpb.SettlePayoutReq{
						IdempotencyKey: "PAYOUT_PARTIAL_1:" + order.OrderNo,
						OrderNo:        order.OrderNo,
						MerchantId:     uint64(order.MerchantId),
						Currency:       order.Currency,
						Outcome:        "PARTIAL_SUCCESS",
						DeductAmount:   ps.DeductAmount.String(),
						UnfreezeAmount: autoUnfreeze.String(),
						MerchantFee:    order.MerchantFee.String(),
						SubSeq:         1,
						TraceId:        "comp-payout-ledger-" + order.OrderNo,
					}
				}
				if settleReq == nil {
					continue
				}
				callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				sResp, sErr := svcCtx.LedgerRpc.SettlePayout(callCtx, settleReq)
				cancel()
				if sErr != nil {
					logx.Errorf("payout compensation SettlePayout failed order_no=%s: %v", order.OrderNo, sErr)
					continue
				}
				order.LedgerJournalNo = sResp.JournalNo
				if err := svcCtx.OrderModel.Update(ctx, order); err == nil {
					settled++
				}
			}
		}
	}

	// 2. 补通知：终态但 notify_status=0 且存在 notify_url 的代付订单
	if svcCtx.NotifyRpc != nil {
		var ids []int64
		if err := svcCtx.DB.QueryRowsCtx(ctx, &ids,
			"SELECT `id` FROM `t_payout_order` WHERE `status` IN (?, ?, ?, ?) AND `notify_status` = ? AND `notify_url` <> '' ORDER BY `id` ASC LIMIT ?",
			statemachine.OrderStatusSuccess, statemachine.OrderStatusPartialSuccess,
			statemachine.OrderStatusFailed, statemachine.OrderStatusCanceled,
			statemachine.NotifyStatusNone, batchSize,
		); err == nil {
			for _, id := range ids {
				if ctx.Err() != nil {
					return
				}
				order, err := svcCtx.OrderModel.FindOne(ctx, id)
				if err != nil || order == nil || int32(order.NotifyStatus) != statemachine.NotifyStatusNone || strings.TrimSpace(order.NotifyUrl) == "" {
					continue
				}
				eventType := "PAYOUT_SUCCESS"
				switch int32(order.Status) {
				case statemachine.OrderStatusPartialSuccess:
					eventType = "PAYOUT_PARTIAL"
				case statemachine.OrderStatusFailed, statemachine.OrderStatusCanceled:
					eventType = "PAYOUT_FAIL"
				}
				callCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
				enqueueMerchantPayoutNotify(callCtx, svcCtx, order, eventType, "comp-payout-notify-"+order.OrderNo)
				cancel()
				if int32(order.NotifyStatus) != statemachine.NotifyStatusNone {
					notified++
				}
			}
		}
	}

	// 3. 超时自动取消大额二次确认单并解冻资金
	var confirmIDs []int64
	if err := svcCtx.DB.QueryRowsCtx(ctx, &confirmIDs,
		"SELECT `id` FROM `t_payout_confirm` WHERE `status` = ? AND `expire_at` IS NOT NULL AND `expire_at` <= UTC_TIMESTAMP() ORDER BY `expire_at` ASC LIMIT ?",
		statemachine.ConfirmStatusPending, batchSize,
	); err == nil {
		now := time.Now().UTC().Truncate(time.Second)
		for _, id := range confirmIDs {
			if ctx.Err() != nil {
				return
			}
			cf, err := svcCtx.ConfirmModel.FindOne(ctx, id)
			if err != nil || cf == nil || int32(cf.Status) != statemachine.ConfirmStatusPending {
				continue
			}
			cf.Status = int64(statemachine.ConfirmStatusTimeout)
			cf.ConfirmedBy = "system_timeout"
			cf.ConfirmedAt = sql.NullTime{Time: now, Valid: true}
			cf.RejectReason = "auto canceled after confirm expire_at"
			won, casErr := svcCtx.ConfirmModel.UpdateStatusCAS(ctx, cf, int64(statemachine.ConfirmStatusPending))
			if casErr != nil || !won {
				continue
			}
			order, oErr := svcCtx.OrderModel.FindOneByOrderNo(ctx, cf.OrderNo)
			if oErr != nil || order == nil {
				continue
			}
			callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			_, _, tErr := applyPayoutTransition(callCtx, svcCtx, order, payoutTransitionInput{
				TraceID:        "comp-payout-timeout-" + cf.ConfirmNo,
				EventType:      statemachine.EventConfirmReview,
				OperatorType:   1,
				StandardStatus: "CANCELED",
				StdErrorCode:   "CONFIRM_TIMEOUT",
				FailReason:     cf.RejectReason,
			})
			cancel()
			if tErr == nil {
				timedOut++
			}
		}
	}

	// 4. 卡单自愈：扫描停留在 QUEUED(2) 超过 60 秒且已冻结资金的代付单（如 ApproveConfirm 放行后进程宕机未派发），
	//    杜绝资金永久冻结在 QUEUED 状态。
	if svcCtx.ChannelRpc != nil {
		var queuedIDs []int64
		if err := svcCtx.DB.QueryRowsCtx(ctx, &queuedIDs,
			"SELECT `id` FROM `t_payout_order` WHERE `status` = ? AND dispatch_ready=1 AND `freeze_no` <> '' AND `updated_at` <= UTC_TIMESTAMP() - INTERVAL 60 SECOND ORDER BY `updated_at`, `id` LIMIT ?",
			statemachine.OrderStatusQueued, batchSize,
		); err == nil {
			for _, id := range queuedIDs {
				if ctx.Err() != nil {
					return
				}
				order, err := svcCtx.OrderModel.FindOne(ctx, id)
				if err != nil || order == nil || int32(order.Status) != statemachine.OrderStatusQueued {
					continue
				}
				callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				if isCardPayout(order.MethodCode, order.PayeeType, order.PayeeAccount) && isMaskedAccount(order.PayeeAccount) {
					// 卡出款严禁落明文 PAN：若在同步派发前宕机，数据库无明文卡号可重发，安全置 FAILED 并解冻资金供商户重试
					_, _, fErr := applyPayoutTransition(callCtx, svcCtx, order, payoutTransitionInput{
						TraceID:        "comp-payout-queued-" + order.OrderNo,
						EventType:      statemachine.EventCronSync,
						OperatorType:   1,
						StandardStatus: "FINAL_FAIL",
						StdErrorCode:   "CARD_DISPATCH_INTERRUPTED",
						FailReason:     "card payout interrupted before upstream dispatch; funds unfrozen safely",
					})
					if fErr != nil {
						logx.Errorf("payout compensation unfreeze interrupted card order failed order_no=%s: %v", order.OrderNo, fErr)
					} else {
						settled++
					}
					cancel()
					continue
				}
				if dErr := dispatchPayoutToChannel(callCtx, svcCtx, order, nil, "comp-payout-queued-"+order.OrderNo, 0, nil); dErr != nil {
					logx.Errorf("payout compensation redispatch queued order failed order_no=%s: %v", order.OrderNo, dErr)
					_, _ = svcCtx.DB.ExecCtx(ctx, "UPDATE t_payout_order SET updated_at=UTC_TIMESTAMP() WHERE id=? AND status=? AND dispatch_ready=1", id, statemachine.OrderStatusQueued)
				}
				cancel()
			}
		}
	}

	// 历史排队单没有可证明尚未派发的标记；新单发出指令后也可能在回包前中断。两类都只查原通道。
	if svcCtx.ChannelRpc != nil {
		var uncertain []string
		err := svcCtx.DB.QueryRowsCtx(ctx, &uncertain, `SELECT order_no FROM t_payout_order
    WHERE status IN (?,?) AND dispatch_ready=0 AND freeze_no<>'' AND channel_order_no=''
      AND updated_at <= ? ORDER BY updated_at, id LIMIT ?`,
			statemachine.OrderStatusQueued, statemachine.OrderStatusProcessing, time.Now().UTC().Add(-payoutSubmissionRecoveryDelay), batchSize)
		if err != nil {
			logx.WithContext(ctx).Errorf("scan uncertain payout submissions: %v", err)
		}
		for _, orderNo := range uncertain {
			if ctx.Err() != nil {
				return
			}
			callCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			_, err := NewSyncPayoutOrderLogic(callCtx, svcCtx).SyncPayoutOrder(&pb.SyncPayoutOrderReq{
				OrderNo: orderNo, TraceId: "recover-payout-submit-" + orderNo, TriggerType: 1,
			})
			cancel()
			if err != nil {
				logx.WithContext(ctx).Errorf("recover payout submission order_no=%s: %v", orderNo, err)
			}
			_, _ = svcCtx.DB.ExecCtx(ctx, "UPDATE t_payout_order SET updated_at=UTC_TIMESTAMP() WHERE order_no=? AND status IN (?,?) AND dispatch_ready=0",
				orderNo, statemachine.OrderStatusQueued, statemachine.OrderStatusProcessing)
		}
	}

	// 5. 二次确认定时催办巡检：按商户策略 confirm_remind_1_min / confirm_remind_2_min 自动发送首次与二次催办事件
	runPayoutConfirmReminders(ctx, svcCtx, batchSize)

	return settled, notified, timedOut
}

// runPayoutConfirmReminders 扫描待确认代付单，按策略配置的首次/二次催办间隔递增 remind_count 并写入催办 Outbox 事件。
func runPayoutConfirmReminders(ctx context.Context, svcCtx *svc.ServiceContext, batchSize int) int {
	if svcCtx == nil || svcCtx.DB == nil || svcCtx.ConfirmModel == nil {
		return 0
	}
	var confirmIDs []int64
	if err := svcCtx.DB.QueryRowsCtx(ctx, &confirmIDs,
		"SELECT `id` FROM `t_payout_confirm` WHERE `status` = ? AND `remind_count` < 2 ORDER BY `created_at` ASC LIMIT ?",
		statemachine.ConfirmStatusPending, batchSize,
	); err != nil || len(confirmIDs) == 0 {
		return 0
	}

	now := time.Now().UTC().Truncate(time.Second)
	reminded := 0
	for _, id := range confirmIDs {
		if ctx.Err() != nil {
			return reminded
		}
		cf, err := svcCtx.ConfirmModel.FindOne(ctx, id)
		if err != nil || cf == nil || int32(cf.Status) != statemachine.ConfirmStatusPending || cf.RemindCount >= 2 {
			continue
		}
		// 读取商户策略催办阈值（默认 10 分钟首次、20 分钟二次）
		remind1Min, remind2Min := int64(10), int64(20)
		if svcCtx.MerchantPolicyModel != nil {
			if p, pErr := svcCtx.MerchantPolicyModel.FindOneByMerchantIdAppIdCurrency(ctx, cf.MerchantId, 0, cf.Currency); pErr == nil && p != nil {
				remind1Min, remind2Min = p.ConfirmRemind1Min, p.ConfirmRemind2Min
			} else if p, pErr := svcCtx.MerchantPolicyModel.FindOneByMerchantIdAppIdCurrency(ctx, cf.MerchantId, 0, ""); pErr == nil && p != nil {
				remind1Min, remind2Min = p.ConfirmRemind1Min, p.ConfirmRemind2Min
			}
		}
		elapsedMin := int64(now.Sub(cf.CreatedAt.UTC()).Minutes())
		nextCount := int64(0)
		if cf.RemindCount == 0 && remind1Min > 0 && elapsedMin >= remind1Min {
			nextCount = 1
		} else if cf.RemindCount == 1 && remind2Min > 0 && elapsedMin >= remind2Min {
			nextCount = 2
		}
		if nextCount == 0 {
			continue
		}
		cf.RemindCount = nextCount
		cf.LastRemindedAt = sql.NullTime{Time: now, Valid: true}
		if updErr := svcCtx.ConfirmModel.Update(ctx, cf); updErr != nil {
			continue
		}
		writePayoutOutbox(ctx, svcCtx, "trade.payout.confirm_reminded", cf.ConfirmNo, map[string]any{
			"confirm_no":        cf.ConfirmNo,
			"order_no":          cf.OrderNo,
			"merchant_id":       cf.MerchantId,
			"merchant_no":       cf.MerchantNo,
			"currency":          cf.Currency,
			"amount":            cf.Amount.String(),
			"confirm_reason":    cf.ConfirmReason,
			"allowed_approvers": cf.AllowedApprovers,
			"remind_count":      cf.RemindCount,
			"trigger":           "scheduled",
			"reminded_at":       now.Format(time.RFC3339),
		})
		reminded++
	}
	return reminded
}

// StartPayoutMaintenanceLoop 启动 payout-rpc 后台自愈补偿循环，周期执行漏结算补单、漏通知补推与二次确认超时解冻。
func StartPayoutMaintenanceLoop(ctx context.Context, svcCtx *svc.ServiceContext, interval time.Duration, batchSize int) func() {
	if interval <= 0 {
		return func() {}
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	orderSyncTracker := NewPayoutOrderSyncTracker()
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				s, n, t := RunPayoutCompensationBatch(runCtx, svcCtx, batchSize)
				if s > 0 || n > 0 || t > 0 {
					logx.Infof("payout maintenance batch completed: settled=%d notified=%d timed_out=%d", s, n, t)
				}
				syncCnt, trCnt := orderSyncTracker.RunBatch(runCtx, svcCtx, batchSize, time.Now().UTC())
				if syncCnt > 0 || trCnt > 0 {
					logx.Infof("payout order sync batch completed: synced=%d transitioned=%d", syncCnt, trCnt)
				}
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
