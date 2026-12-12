package logic

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	chpb "trade_go/app/channel/rpc/pb"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
)

const defaultPayinOrderSyncInterval = 60 * time.Second

// PayinOrderSyncTracker 按各个 MID 配置的同步开关与间隔秒数定时轮询未终态代收订单。
type PayinOrderSyncTracker struct {
	mu                sync.Mutex
	lastSyncByAccount map[string]time.Time
}

// NewPayinOrderSyncTracker 创建代收订单定时同步调度跟踪器。
func NewPayinOrderSyncTracker() *PayinOrderSyncTracker {
	return &PayinOrderSyncTracker{
		lastSyncByAccount: make(map[string]time.Time),
	}
}

// RunBatch 扫描启用了定时同步订单状态的 MID，对其近 24 小时内仍处于 PENDING 的订单调用 SyncPayinOrder 推进终态。
func (t *PayinOrderSyncTracker) RunBatch(ctx context.Context, svcCtx *svc.ServiceContext, batchSize int, now time.Time) (synced, transitioned int) {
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
		effInterval := defaultPayinOrderSyncInterval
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
			"SELECT `order_no` FROM `t_payin_order` WHERE `account_code` = ? AND `status` = ? AND `created_at` >= UTC_TIMESTAMP() - INTERVAL 24 HOUR ORDER BY `id` ASC LIMIT ?",
			acctCode, statemachine.OrderStatusPending, batchSize,
		); qErr != nil || len(orderNos) == 0 {
			continue
		}

		for _, orderNo := range orderNos {
			if ctx.Err() != nil {
				return synced, transitioned
			}
			callCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			resp, sErr := NewSyncPayinOrderLogic(callCtx, svcCtx).SyncPayinOrder(&pb.SyncPayinOrderReq{
				TraceId:     "cron-payin-sync-" + orderNo,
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

// RunPayinCompensationBatch 执行一轮代收域跨服务自愈补偿巡检：
//  1. 漏入账自愈：扫描 status=SUCCESS 且 ledger_status=0 的订单，幂等重放 ledger_rpc.CreditPayin；
//  2. 漏通知自愈：扫描终态（SUCCESS/FAILED）且 notify_status=0、配置了 notify_url 的订单，幂等重放 notify_rpc.EnqueueWebhook；
//  3. 超时自动关单：扫描 status IN (INIT, PENDING) 且已过 expired_at 的待支付订单，通过 CAS 原子关闭为 EXPIRED。
func RunPayinCompensationBatch(ctx context.Context, svcCtx *svc.ServiceContext, batchSize int) (credited, notified, expired int) {
	if svcCtx == nil || svcCtx.DB == nil {
		return 0, 0, 0
	}
	if batchSize <= 0 {
		batchSize = 50
	}

	// 1. 补账：已支付成功但上次 ledger_rpc 抖动未完成入账的订单
	if svcCtx.LedgerRpc != nil {
		var ids []int64
		if err := svcCtx.DB.QueryRowsCtx(ctx, &ids,
			"SELECT `id` FROM `t_payin_order` WHERE `status` = ? AND `ledger_status` = ? ORDER BY `id` ASC LIMIT ?",
			statemachine.OrderStatusSuccess, statemachine.LedgerStatusUncredited, batchSize,
		); err == nil {
			for _, id := range ids {
				if ctx.Err() != nil {
					return
				}
				order, err := svcCtx.OrderModel.FindOne(ctx, id)
				if err != nil || order == nil || int32(order.Status) != statemachine.OrderStatusSuccess || int32(order.LedgerStatus) != statemachine.LedgerStatusUncredited {
					continue
				}
				creditAmt := order.ActualPaidAmount
				if !creditAmt.IsPositive() {
					creditAmt = order.Amount
				}
				callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				_, lErr := svcCtx.LedgerRpc.CreditPayin(callCtx, &ledgerpb.CreditPayinReq{
					IdempotencyKey: "PAYIN_CREDIT:" + order.OrderNo,
					OrderNo:        order.OrderNo,
					MerchantId:     uint64(order.MerchantId),
					Currency:       order.Currency,
					OrderAmount:    creditAmt.String(),
					MerchantFee:    order.MerchantFee.String(),
					TraceId:        "comp-payin-ledger-" + order.OrderNo,
				})
				cancel()
				if lErr != nil {
					logx.Errorf("payin compensation CreditPayin failed order_no=%s: %v", order.OrderNo, lErr)
					continue
				}
				order.LedgerStatus = int64(statemachine.LedgerStatusCredited)
				if err := svcCtx.OrderModel.Update(ctx, order); err == nil {
					credited++
				}
			}
		}
	}

	// 2. 补通知：已达终态但上次 notify_rpc 短暂不可用导致漏推的订单
	if svcCtx.NotifyRpc != nil {
		var ids []int64
		if err := svcCtx.DB.QueryRowsCtx(ctx, &ids,
			"SELECT `id` FROM `t_payin_order` WHERE `status` IN (?, ?) AND `notify_status` = ? AND `notify_url` <> '' ORDER BY `id` ASC LIMIT ?",
			statemachine.OrderStatusSuccess, statemachine.OrderStatusFailed, statemachine.NotifyStatusNone, batchSize,
		); err == nil {
			for _, id := range ids {
				if ctx.Err() != nil {
					return
				}
				order, err := svcCtx.OrderModel.FindOne(ctx, id)
				if err != nil || order == nil || int32(order.NotifyStatus) != statemachine.NotifyStatusNone || strings.TrimSpace(order.NotifyUrl) == "" {
					continue
				}
				eventType := "PAYIN_SUCCESS"
				if int32(order.Status) == statemachine.OrderStatusFailed {
					eventType = "PAYIN_FAIL"
				}
				callCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
				enqueueMerchantPayinNotify(callCtx, svcCtx, order, eventType, "comp-payin-notify-"+order.OrderNo)
				cancel()
				if int32(order.NotifyStatus) != statemachine.NotifyStatusNone {
					notified++
				}
			}
		}
	}

	// 3. 超时自动关单：已超过 expired_at 仍停留在待支付/支付中的订单
	var expiredOrderNos []string
	if err := svcCtx.DB.QueryRowsCtx(ctx, &expiredOrderNos,
		"SELECT `order_no` FROM `t_payin_order` WHERE `status` IN (?, ?) AND `expired_at` IS NOT NULL AND `expired_at` <= UTC_TIMESTAMP() ORDER BY `expired_at` ASC LIMIT ?",
		statemachine.OrderStatusInit, statemachine.OrderStatusPending, batchSize,
	); err == nil {
		for _, orderNo := range expiredOrderNos {
			if ctx.Err() != nil {
				return
			}
			callCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			resp, err := NewClosePayinOrderLogic(callCtx, svcCtx).ClosePayinOrder(&pb.ClosePayinOrderReq{
				TraceId:    "comp-payin-expire-" + orderNo,
				OrderNo:    orderNo,
				Reason:     "auto closed after order expired_at",
				OperatorId: 0,
			})
			cancel()
			if err == nil && resp != nil && resp.Closed {
				expired++
			}
		}
	}

	// 4. 在途退款查单自愈：扫描近 7 天内滞留超过 3 分钟的 PENDING/REFUNDING 退款单，主动查单推进终态并回写预拒付
	if svcCtx.ChannelRpc != nil {
		var stuckRefundNos []string
		if err := svcCtx.DB.QueryRowsCtx(ctx, &stuckRefundNos,
			"SELECT `refund_no` FROM `t_payin_refund` WHERE `status` IN (?, ?) AND `created_at` <= UTC_TIMESTAMP() - INTERVAL 3 MINUTE AND `created_at` >= UTC_TIMESTAMP() - INTERVAL 7 DAY ORDER BY `id` ASC LIMIT ?",
			statemachine.RefundStatusInit, statemachine.RefundStatusPending, batchSize,
		); err == nil {
			for _, refundNo := range stuckRefundNos {
				if ctx.Err() != nil {
					return
				}
				callCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
				_, _ = NewSyncPayinRefundLogic(callCtx, svcCtx).SyncPayinRefund(&pb.SyncPayinRefundReq{
					TraceId:     "comp-payin-refund-" + refundNo,
					RefundNo:    refundNo,
					TriggerType: 1,
					OperatorId:  0,
				})
				cancel()
			}
		}
	}
	// 5. 国际卡预授权超期自动释放：超过 7 天仍处于 AUTHORIZED 未请款的订单，自动发起 Void 释放持卡人授权额度
	if svcCtx.ChannelRpc != nil {
		var expiredAuthOrderNos []string
		if err := svcCtx.DB.QueryRowsCtx(ctx, &expiredAuthOrderNos,
			"SELECT `order_no` FROM `t_payin_order` WHERE `status` = ? AND `trade_mode` = 2 AND `created_at` <= UTC_TIMESTAMP() - INTERVAL 7 DAY ORDER BY `id` ASC LIMIT ?",
			statemachine.OrderStatusAuthorized, batchSize,
		); err == nil {
			for _, orderNo := range expiredAuthOrderNos {
				if ctx.Err() != nil {
					return
				}
				callCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
				resp, vErr := NewVoidPayinOrderLogic(callCtx, svcCtx).VoidPayinOrder(&pb.VoidPayinOrderReq{
					TraceId:      "comp-payin-preauth-void-" + orderNo,
					OrderNo:      orderNo,
					Reason:       "auto voided after 7-day preauth expiration",
					OperatorType: 1, // 1: 系统定时释放
					OperatorId:   0,
				})
				cancel()
				if vErr == nil && resp != nil && resp.Voided {
					expired++
				}
			}
		}
	}
	return credited, notified, expired
}

// StartPayinMaintenanceLoop 启动 payin-rpc 后台自愈补偿循环，周期执行补账、补通知与超时关单。
func StartPayinMaintenanceLoop(ctx context.Context, svcCtx *svc.ServiceContext, interval time.Duration, batchSize int) func() {
	if interval <= 0 {
		return func() {}
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	orderSyncTracker := NewPayinOrderSyncTracker()
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				c, n, e := RunPayinCompensationBatch(runCtx, svcCtx, batchSize)
				if c > 0 || n > 0 || e > 0 {
					logx.Infof("payin maintenance batch completed: credited=%d notified=%d expired=%d", c, n, e)
				}
				s, tr := orderSyncTracker.RunBatch(runCtx, svcCtx, batchSize, time.Now().UTC())
				if s > 0 || tr > 0 {
					logx.Infof("payin order sync batch completed: synced=%d transitioned=%d", s, tr)
				}
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
