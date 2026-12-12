package logic

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// StartSettlementWorker 启动账务域后台自动清结算巡检协程：
// 周期性扫描到期 D+N/T+N 待结算台账（t_ledger_pending_item）与到期滚动保证金（t_ledger_reserve_record），
// 确保两类锁定资金按期自动释放至可用余额并执行三级自动抵扣瀑布，避免资金“只进不出”。
func StartSettlementWorker(ctx context.Context, svcCtx *svc.ServiceContext) func() {
	if svcCtx == nil || !svcCtx.Config.SettlementWorker.Enabled {
		return func() {}
	}
	interval := time.Duration(svcCtx.Config.SettlementWorker.IntervalSeconds) * time.Second
	if interval <= 0 {
		interval = 60 * time.Second
	}
	batchSize := int32(svcCtx.Config.SettlementWorker.BatchSize)
	if batchSize <= 0 {
		batchSize = 100
	}

	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		runOnce := func() {
			sResp, sErr := NewRunDueSettlementsLogic(workerCtx, svcCtx).RunDueSettlements(&pb.RunDueSettlementsReq{Limit: batchSize})
			if sErr != nil {
				logx.Errorf("ledger settlement worker RunDueSettlements failed: %v", sErr)
			} else if sResp != nil && (sResp.ProcessedCount > 0 || sResp.FailedCount > 0) {
				logx.Infof("ledger settlement worker released settlements: processed=%d failed=%d amount=%s",
					sResp.ProcessedCount, sResp.FailedCount, sResp.TotalReleasedAmount)
			}

			rResp, rErr := NewRunDueReservesLogic(workerCtx, svcCtx).RunDueReserves(&pb.RunDueReservesReq{Limit: batchSize})
			if rErr != nil {
				logx.Errorf("ledger settlement worker RunDueReserves failed: %v", rErr)
			} else if rResp != nil && (rResp.ProcessedCount > 0 || rResp.FailedCount > 0) {
				logx.Infof("ledger settlement worker released rolling reserves: processed=%d failed=%d amount=%s",
					rResp.ProcessedCount, rResp.FailedCount, rResp.TotalReleasedAmount)
			}
		}

		for {
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
				runOnce()
			}
		}
	}()

	return func() {
		cancel()
		<-done
	}
}
