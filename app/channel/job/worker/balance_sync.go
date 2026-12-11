// Package worker 提供 channel-job 后台守护任务的纯业务执行器：
//   - BalanceSyncWorker：定时巡检全部启用中的上游通道子商户余额快照，更新 t_channel_balance 并对低水位自动写入 Outbox 预警事件；
//   - OutboxRelay：基于 pkg/outbox 可靠捞取 trade_channel.t_outbox_event 并投递至 Redis Stream / HTTP 桥接 / 自定义 MQ Publisher。
package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/model"
	"trade_go/pkg/idgen"
	"trade_go/pkg/outbox"
)

// BalanceSyncConfig 定义渠道余额定时巡检刷新任务的调度与并发参数。
type BalanceSyncConfig struct {
	Interval       time.Duration // 巡检周期（默认 5 分钟）
	PerCallTimeout time.Duration // 单个子商户单币种查询超时（默认 15 秒）
	Concurrency    int           // 最大并发外呼数（默认 4，避免瞬间打满上游限流）
	NowFunc        func() time.Time
}

// BalanceSyncReport 汇总单轮余额定时巡检的执行结果指标。
type BalanceSyncReport struct {
	Scanned         int // 本轮实际触发查询的 (account, currency) 目标总数
	Skipped         int // 因未到 MID 自定义同步间隔而跳过的目标数
	Succeeded       int // 查询并刷新快照成功数
	Failed          int // 上游查询失败或超时数
	Unsupported     int // 上游通道声明不支持查余额而跳过数
	AlertsTriggered int // 触发低水位预警（available < alert_threshold）笔数
}

// BalanceSyncWorker 定时扫描 trade_channel 启用中的子商户账号，通过统一 Dispatcher 查询四维余额并刷新快照与低水位预警。
type BalanceSyncWorker struct {
	db            sqlx.SqlConn
	adapters      *adapter.Registry
	dispatcher    *adapter.Dispatcher
	balanceModel  model.TChannelBalanceModel
	auditLogModel model.TChannelAuditLogModel
	idGen         *idgen.Generator
	cfg           BalanceSyncConfig
}

// NewBalanceSyncWorker 创建渠道余额定时巡检工作器实例。
func NewBalanceSyncWorker(
	db sqlx.SqlConn,
	adapters *adapter.Registry,
	dispatcher *adapter.Dispatcher,
	balanceModel model.TChannelBalanceModel,
	auditLogModel model.TChannelAuditLogModel,
	idGen *idgen.Generator,
	cfg BalanceSyncConfig,
) *BalanceSyncWorker {
	if cfg.Interval <= 0 {
		cfg.Interval = 5 * time.Minute
	}
	if cfg.PerCallTimeout <= 0 {
		cfg.PerCallTimeout = 15 * time.Second
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 4
	}
	if cfg.NowFunc == nil {
		cfg.NowFunc = func() time.Time { return time.Now().UTC() }
	}
	return &BalanceSyncWorker{
		db:            db,
		adapters:      adapters,
		dispatcher:    dispatcher,
		balanceModel:  balanceModel,
		auditLogModel: auditLogModel,
		idGen:         idGen,
		cfg:           cfg,
	}
}

type syncTarget struct {
	ChannelID   int64  `db:"channel_id"`
	ChannelCode string `db:"channel_code"`
	AdapterCode string `db:"adapter_code"`
	AccountID   int64  `db:"account_id"`
	AccountCode string `db:"account_code"`
	Currency    string `db:"currency"`
}

// ShouldSyncBalance 判断当前时间是否达到该账号/币种的余额同步间隔；
// accountIntervalSec <= 0 时自动回退为系统默认周期 defaultInterval。
func ShouldSyncBalance(now time.Time, lastQueryAt *time.Time, accountIntervalSec int64, defaultInterval time.Duration) bool {
	effInterval := defaultInterval
	if accountIntervalSec > 0 {
		effInterval = time.Duration(accountIntervalSec) * time.Second
	}
	if effInterval <= 0 || lastQueryAt == nil || lastQueryAt.IsZero() {
		return true
	}
	return now.Sub(*lastQueryAt) >= effInterval
}

// Run 启动周期性余额巡检循环直至 ctx 被取消（按高频心跳扫描到期 MID，启动后立即执行首轮）。
func (w *BalanceSyncWorker) Run(ctx context.Context) error {
	tick := w.cfg.Interval
	if tick > 10*time.Second {
		tick = 10 * time.Second
	}
	if tick < time.Second {
		tick = time.Second
	}
	timer := time.NewTimer(0)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			rep, err := w.RunDueOnce(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				logx.Errorf("channel_job balance_sync round failed: %v", err)
			} else if rep.Scanned > 0 {
				logx.Infof("channel_job balance_sync done: scanned=%d skipped=%d ok=%d failed=%d unsupported=%d alerts=%d",
					rep.Scanned, rep.Skipped, rep.Succeeded, rep.Failed, rep.Unsupported, rep.AlertsTriggered)
			}
			timer.Reset(tick)
		}
	}
}

// RunOnce 立即对全部已开启定时余额同步的渠道子商户执行一轮刷新（忽略各 MID 间隔冷却，适用于 -once 模式）。
func (w *BalanceSyncWorker) RunOnce(ctx context.Context) (*BalanceSyncReport, error) {
	return w.runRound(ctx, false)
}

// RunDueOnce 按各 MID 配置的 sync_balance_interval_sec（0=系统默认）仅刷新已到期的账号余额。
func (w *BalanceSyncWorker) RunDueOnce(ctx context.Context) (*BalanceSyncReport, error) {
	return w.runRound(ctx, true)
}

func (w *BalanceSyncWorker) runRound(ctx context.Context, respectInterval bool) (*BalanceSyncReport, error) {
	if w.db == nil || w.dispatcher == nil {
		return &BalanceSyncReport{}, nil
	}
	targets, skipped, err := w.discoverTargets(ctx, respectInterval)
	if err != nil {
		return nil, err
	}
	report := &BalanceSyncReport{
		Scanned: len(targets),
		Skipped: skipped,
	}
	if len(targets) == 0 {
		return report, nil
	}

	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		sem = make(chan struct{}, w.cfg.Concurrency)
	)
	for _, tgt := range targets {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(t syncTarget) {
			defer wg.Done()
			defer func() { <-sem }()

			status, alerted := w.syncOne(ctx, t)
			mu.Lock()
			switch status {
			case 1:
				report.Succeeded++
			case 3:
				report.Unsupported++
			default:
				report.Failed++
			}
			if alerted {
				report.AlertsTriggered++
			}
			mu.Unlock()
		}(tgt)
	}
	wg.Wait()
	return report, nil
}

// discoverTargets 汇总全部启用且开启了 sync_balance_enabled=1 的通道子商户需要巡检的 (account, currency) 去重列表：
// 1. t_channel_balance 中已有且 auto_query_supported=1 的记录；
// 2. t_channel_product 中启用产品涉及的币种；
// 3. 若某启用子商户尚无产品/余额记录，则兜底取 settlement_currency 或 limit_currency。
func (w *BalanceSyncWorker) discoverTargets(ctx context.Context, respectInterval bool) ([]syncTarget, int, error) {
	type acctRow struct {
		ChannelID              int64  `db:"channel_id"`
		ChannelCode            string `db:"channel_code"`
		AdapterCode            string `db:"adapter_code"`
		AccountID              int64  `db:"account_id"`
		AccountCode            string `db:"account_code"`
		SettlementCurrency     string `db:"settlement_currency"`
		LimitCurrency          string `db:"limit_currency"`
		SyncBalanceIntervalSec int64  `db:"sync_balance_interval_sec"`
	}
	const acctSQL = "SELECT c.`id` AS `channel_id`, c.`channel_code`, c.`adapter_code`, " +
		"a.`id` AS `account_id`, a.`account_code`, a.`settlement_currency`, a.`limit_currency`, a.`sync_balance_interval_sec` " +
		"FROM `t_channel_account` a INNER JOIN `t_channel` c ON a.`channel_id` = c.`id` " +
		"WHERE a.`status` = 1 AND c.`status` = 1 AND a.`sync_balance_enabled` = 1 ORDER BY a.`id` ASC"

	var accts []acctRow
	if err := w.db.QueryRowsCtx(ctx, &accts, acctSQL); err != nil {
		return nil, 0, err
	}
	if len(accts) == 0 {
		return nil, 0, nil
	}

	acctByID := make(map[int64]acctRow, len(accts))
	ccySetByAcct := make(map[int64]map[string]struct{}, len(accts))
	disabledAutoByKey := make(map[string]struct{})
	lastQueryAtByKey := make(map[string]time.Time)
	for _, a := range accts {
		acctByID[a.AccountID] = a
		ccySetByAcct[a.AccountID] = make(map[string]struct{})
	}

	type balKeyRow struct {
		AccountID          int64        `db:"channel_account_id"`
		Currency           string       `db:"currency"`
		AutoQuerySupported int64        `db:"auto_query_supported"`
		LastQueryAt        sql.NullTime `db:"last_query_at"`
	}
	var balRows []balKeyRow
	if err := w.db.QueryRowsCtx(ctx, &balRows, "SELECT `channel_account_id`,`currency`,`auto_query_supported`,`last_query_at` FROM `t_channel_balance`"); err == nil {
		for _, r := range balRows {
			ccy := strings.ToUpper(strings.TrimSpace(r.Currency))
			if ccy == "" {
				continue
			}
			key := balanceTargetKey(r.AccountID, ccy)
			if r.LastQueryAt.Valid {
				lastQueryAtByKey[key] = r.LastQueryAt.Time.UTC()
			}
			if r.AutoQuerySupported == 0 {
				disabledAutoByKey[key] = struct{}{}
				continue
			}
			if set, ok := ccySetByAcct[r.AccountID]; ok {
				set[ccy] = struct{}{}
			}
		}
	}

	type prodCcyRow struct {
		AccountID int64  `db:"channel_account_id"`
		Currency  string `db:"currency"`
	}
	var prodRows []prodCcyRow
	if err := w.db.QueryRowsCtx(ctx, &prodRows, "SELECT DISTINCT `channel_account_id`,`currency` FROM `t_channel_product` WHERE `status` = 1"); err == nil {
		for _, r := range prodRows {
			ccy := strings.ToUpper(strings.TrimSpace(r.Currency))
			if ccy == "" {
				continue
			}
			if _, skip := disabledAutoByKey[balanceTargetKey(r.AccountID, ccy)]; skip {
				continue
			}
			if set, ok := ccySetByAcct[r.AccountID]; ok {
				set[ccy] = struct{}{}
			}
		}
	}

	now := w.cfg.NowFunc().UTC()
	out := make([]syncTarget, 0, len(accts))
	skipped := 0
	for _, a := range accts {
		set := ccySetByAcct[a.AccountID]
		if len(set) == 0 {
			fallback := strings.ToUpper(strings.TrimSpace(a.SettlementCurrency))
			if fallback == "" {
				fallback = strings.ToUpper(strings.TrimSpace(a.LimitCurrency))
			}
			if fallback != "" {
				if _, skip := disabledAutoByKey[balanceTargetKey(a.AccountID, fallback)]; !skip {
					set[fallback] = struct{}{}
				}
			}
		}
		for ccy := range set {
			if respectInterval {
				var lastAtPtr *time.Time
				if lastAt, ok := lastQueryAtByKey[balanceTargetKey(a.AccountID, ccy)]; ok {
					t := lastAt
					lastAtPtr = &t
				}
				if !ShouldSyncBalance(now, lastAtPtr, a.SyncBalanceIntervalSec, w.cfg.Interval) {
					skipped++
					continue
				}
			}
			out = append(out, syncTarget{
				ChannelID:   a.ChannelID,
				ChannelCode: a.ChannelCode,
				AdapterCode: a.AdapterCode,
				AccountID:   a.AccountID,
				AccountCode: a.AccountCode,
				Currency:    ccy,
			})
		}
	}
	return out, skipped, nil
}

func (w *BalanceSyncWorker) syncOne(ctx context.Context, t syncTarget) (queryStatus int64, alerted bool) {
	now := w.cfg.NowFunc().UTC()

	// 先检查适配器能力声明，不支持查余额时标记 auto_query_supported=0 避免无效轮询
	if w.adapters != nil {
		if adp, ok := w.adapters.Get(t.AdapterCode); ok && !adp.Metadata().Capabilities.SupportsBalance {
			w.persist(ctx, t, nil, 0, 3, "adapter does not support balance query", now)
			return 3, false
		}
	}

	callCtx, cancel := context.WithTimeout(ctx, w.cfg.PerCallTimeout)
	resp, callErr := w.dispatcher.QueryBalance(callCtx, t.AccountCode, adapter.BalanceRequest{Currency: t.Currency})
	cancel()

	if callErr != nil {
		qStatus := int64(2)
		autoSup := int64(1)
		if errors.Is(callErr, adapter.ErrNotSupported) {
			qStatus = 3
			autoSup = 0
		}
		w.persist(ctx, t, nil, autoSup, qStatus, callErr.Error(), now)
		return qStatus, false
	}
	if resp == nil {
		return 1, false
	}
	lowAlert := w.persist(ctx, t, resp, 1, 1, "", now)
	return 1, lowAlert
}

func (w *BalanceSyncWorker) persist(
	ctx context.Context,
	t syncTarget,
	bal *adapter.BalanceResponse,
	autoSupported, queryStatus int64,
	queryErr string,
	now time.Time,
) bool {
	if w.balanceModel == nil {
		return false
	}
	existing, err := w.balanceModel.FindOneByChannelAccountIdCurrency(ctx, t.AccountID, t.Currency)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		logx.Errorf("balance_sync load snapshot failed: account=%s ccy=%s err=%v", t.AccountCode, t.Currency, err)
		return false
	}

	row := &model.TChannelBalance{
		ChannelId:          t.ChannelID,
		ChannelCode:        t.ChannelCode,
		ChannelAccountId:   t.AccountID,
		AccountCode:        t.AccountCode,
		Currency:           t.Currency,
		AutoQuerySupported: autoSupported,
		LastQueryStatus:    queryStatus,
		LastQueryError:     truncateMsg(queryErr, 250),
		LastQueryAt:        sql.NullTime{Time: now, Valid: true},
	}
	if existing != nil {
		row.Id = existing.Id
		row.TotalBalance = existing.TotalBalance
		row.AvailableBalance = existing.AvailableBalance
		row.FrozenBalance = existing.FrozenBalance
		row.PendingBalance = existing.PendingBalance
		row.AlertThreshold = existing.AlertThreshold
		row.LastSuccessAt = existing.LastSuccessAt
	}
	if bal != nil && queryStatus == 1 {
		row.TotalBalance = bal.Total
		row.AvailableBalance = bal.Available
		row.FrozenBalance = bal.Frozen
		row.PendingBalance = bal.Unsettled
		row.LastSuccessAt = sql.NullTime{Time: now, Valid: true}
	}

	if existing == nil {
		res, insErr := w.balanceModel.Insert(ctx, row)
		if insErr != nil {
			logx.Errorf("balance_sync insert snapshot failed: account=%s ccy=%s err=%v", t.AccountCode, t.Currency, insErr)
			return false
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			row.Id = id
		}
	} else {
		if updErr := w.balanceModel.Update(ctx, row); updErr != nil {
			logx.Errorf("balance_sync update snapshot failed: account=%s ccy=%s err=%v", t.AccountCode, t.Currency, updErr)
			return false
		}
	}

	lowAlert := queryStatus == 1 && row.AlertThreshold.IsPositive() && row.AvailableBalance.LessThan(row.AlertThreshold)
	if lowAlert {
		payload := map[string]any{
			"channel_code":      row.ChannelCode,
			"account_id":        row.ChannelAccountId,
			"account_code":      row.AccountCode,
			"currency":          row.Currency,
			"available_balance": row.AvailableBalance.String(),
			"total_balance":     row.TotalBalance.String(),
			"alert_threshold":   row.AlertThreshold.String(),
			"source":            "channel_job_balance_sync",
		}
		if w.auditLogModel != nil {
			snap, _ := json.Marshal(payload)
			_, _ = w.auditLogModel.Insert(ctx, &model.TChannelAuditLog{
				TargetType:    6, // 6: 渠道余额
				TargetId:      row.Id,
				ChannelCode:   row.ChannelCode,
				Action:        "BALANCE_LOW_ALERT",
				AfterData:     sql.NullString{String: string(snap), Valid: true},
				TriggerSource: 3, // 3: 定时任务
				OperatorId:    0,
				Reason:        "scheduled balance sync detected available balance below alert_threshold",
			})
		}
		if w.db != nil && w.idGen != nil {
			eventID := w.idGen.Next("EV")
			if oErr := outbox.InsertSessionTx(ctx, w.db, eventID, "trade.channel.balance_low", row.AccountCode, payload); oErr != nil {
				logx.Errorf("balance_sync insert outbox event failed: %v", oErr)
			}
		}
	}
	return lowAlert
}

func balanceTargetKey(accountID int64, currency string) string {
	return decimal.NewFromInt(accountID).String() + ":" + currency
}

func truncateMsg(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
