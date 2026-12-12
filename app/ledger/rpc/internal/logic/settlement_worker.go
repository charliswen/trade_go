package logic

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// StartSettlementWorker 启动账务域后台自动清结算巡检协程：
//  1. 周期性扫描到期 D+N/T+N 待结算台账（t_ledger_pending_item）并自动释放；
//  2. 周期性扫描到期滚动保证金（t_ledger_reserve_record）并自动释放；
//  3. 周期性扫描有可用余额商户的未结清待补扣欠款（t_ledger_pending_deduct）自动追缴；
//  4. 按低频（每 15 分钟）扫描启用中的周期返佣方案（t_ledger_commission_plan）自动出账单。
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

		var lastCommRun time.Time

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

			dResp, dErr := NewRunPendingDeductSweepLogic(workerCtx, svcCtx).RunPendingDeductSweep(&pb.RunPendingDeductSweepReq{Limit: batchSize})
			if dErr != nil {
				logx.Errorf("ledger settlement worker RunPendingDeductSweep failed: %v", dErr)
			} else if dResp != nil && (dResp.ProcessedCount > 0 || dResp.FailedCount > 0) {
				logx.Infof("ledger settlement worker swept pending deducts: processed=%d failed=%d amount=%s",
					dResp.ProcessedCount, dResp.FailedCount, dResp.TotalCollectedAmount)
			}

			now := time.Now().UTC()
			if lastCommRun.IsZero() || now.Sub(lastCommRun) >= 15*time.Minute {
				lastCommRun = now
				cResp, cErr := NewRunDueCommissionStatementsLogic(workerCtx, svcCtx).RunDueCommissionStatements(&pb.RunDueCommissionStatementsReq{Limit: batchSize})
				if cErr != nil {
					logx.Errorf("ledger settlement worker RunDueCommissionStatements failed: %v", cErr)
				} else if cResp != nil && (cResp.GeneratedCount > 0 || cResp.FailedCount > 0) {
					logx.Infof("ledger settlement worker generated commission statements: generated=%d skipped=%d failed=%d",
						cResp.GeneratedCount, cResp.SkippedCount, cResp.FailedCount)
				}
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
