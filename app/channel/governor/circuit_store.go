package governor

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	zredis "github.com/zeromicro/go-zero/core/stores/redis"
)

const redisCircuitHashKey = "ch:circuit:states"

// CircuitStateRecord 为熔断器跨多副本共享的序列化状态记录（不含大体积采样数组，仅同步 OPEN/HALF_OPEN 裁决元数据）。
type CircuitStateRecord struct {
	BizType         int64           `json:"biz_type"`
	ChannelCode     string          `json:"channel_code"`
	AccountID       int64           `json:"account_id"`
	MethodCode      string          `json:"method_code,omitempty"`
	Currency        string          `json:"currency,omitempty"`
	StateChangedAt  int64           `json:"state_changed_at_ns,omitempty"`
	CooldownSeconds int64           `json:"cooldown_seconds,omitempty"`
	RecoverRate     decimal.Decimal `json:"recover_rate"`
	State           CircuitState    `json:"state"`
	RuleCode        string          `json:"rule_code"`
	ActionType      int64           `json:"action_type"`
	DegradeWeight   int64           `json:"degrade_weight"`
	AutoRecover     bool            `json:"auto_recover"`
	NotifyEnabled   bool            `json:"notify_enabled"`
	Reason          string          `json:"reason"`
	OpenedAt        int64           `json:"opened_at"`
	CooldownUntil   int64           `json:"cooldown_until"`
	HalfOpenTarget  int64           `json:"half_open_target"`
	ConsecFails     int64           `json:"consec_fails"`
}

// CircuitStateStore 抽象多副本共享熔断状态的分布式持久化后端（生产接入 Redis Hash，单测/无 Redis 降级纯内存）。
type CircuitStateStore interface {
	SaveState(ctx context.Context, rec CircuitStateRecord) error
	DeleteState(ctx context.Context, bizType int64, channelCode string, accountID int64) error
	LoadState(ctx context.Context, bizType int64, channelCode string, accountID int64) (*CircuitStateRecord, error)
	ListStates(ctx context.Context) ([]CircuitStateRecord, error)
}

// DimensionalCircuitStateStore 扩展旧存储接口，按支付方式与币种区分同一 MID 的状态。
type DimensionalCircuitStateStore interface {
	CircuitStateStore
	DeleteDimensionState(ctx context.Context, bizType int64, channelCode string, accountID int64, methodCode, currency string) error
	LoadDimensionState(ctx context.Context, bizType int64, channelCode string, accountID int64, methodCode, currency string) (*CircuitStateRecord, error)
}

// RedisCircuitStateStore 基于 go-zero Redis Hash 实现多副本实时共享的通道熔断状态存储。
type RedisCircuitStateStore struct {
	rds *zredis.Redis
}

// NewRedisCircuitStateStore 创建 Redis 分布式熔断状态存储器。
func NewRedisCircuitStateStore(rds *zredis.Redis) *RedisCircuitStateStore {
	return &RedisCircuitStateStore{rds: rds}
}

func circuitStoreField(bizType int64, channelCode string, accountID int64, methodCode, currency string) string {
	key := makeCircuitKey(bizType, channelCode, accountID, methodCode, currency)
	if key.methodCode == "" && key.currency == "" {
		return fmt.Sprintf("%d:%s:%d", key.bizType, key.channelCode, key.accountID)
	}
	encode := base64.RawURLEncoding.EncodeToString
	return fmt.Sprintf("v2:%d:%s:%d:%s:%s", key.bizType, encode([]byte(key.channelCode)), key.accountID,
		encode([]byte(key.methodCode)), encode([]byte(key.currency)))
}

// SaveState 将通道熔断状态写入 Redis Hash，使集群内所有副本秒级感知 OPEN / HALF_OPEN 状态。
func (s *RedisCircuitStateStore) SaveState(ctx context.Context, rec CircuitStateRecord) error {
	if s == nil || s.rds == nil {
		return nil
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return s.rds.HsetCtx(ctx, redisCircuitHashKey, circuitStoreField(rec.BizType, rec.ChannelCode, rec.AccountID, rec.MethodCode, rec.Currency), string(b))
}

// DeleteState 清除已恢复 CLOSED 的通道熔断记录。
func (s *RedisCircuitStateStore) DeleteState(ctx context.Context, bizType int64, channelCode string, accountID int64) error {
	return s.DeleteDimensionState(ctx, bizType, channelCode, accountID, "", "")
}

// DeleteDimensionState 删除精确维度记录，不影响同一 MID 的其他币种与支付方式。
func (s *RedisCircuitStateStore) DeleteDimensionState(ctx context.Context, bizType int64, channelCode string, accountID int64, methodCode, currency string) error {
	if s == nil || s.rds == nil {
		return nil
	}
	_, err := s.rds.HdelCtx(ctx, redisCircuitHashKey, circuitStoreField(bizType, channelCode, accountID, methodCode, currency))
	return err
}

// LoadState 从 Redis Hash 读取单个通道/账号的共享熔断状态（未命中返回 nil, nil）。
func (s *RedisCircuitStateStore) LoadState(ctx context.Context, bizType int64, channelCode string, accountID int64) (*CircuitStateRecord, error) {
	return s.LoadDimensionState(ctx, bizType, channelCode, accountID, "", "")
}

// LoadDimensionState 读取精确维度记录，未命中不在存储层回退到旧键。
func (s *RedisCircuitStateStore) LoadDimensionState(ctx context.Context, bizType int64, channelCode string, accountID int64, methodCode, currency string) (*CircuitStateRecord, error) {
	if s == nil || s.rds == nil {
		return nil, nil
	}
	raw, err := s.rds.HgetCtx(ctx, redisCircuitHashKey, circuitStoreField(bizType, channelCode, accountID, methodCode, currency))
	if err != nil {
		if err == zredis.Nil {
			return nil, nil
		}
		return nil, err
	}
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var rec CircuitStateRecord
	if jErr := json.Unmarshal([]byte(raw), &rec); jErr != nil {
		return nil, jErr
	}
	return &rec, nil
}

// ListStates 拉取集群当前全部非 CLOSED 共享熔断记录，供监控看板跨副本聚合展示。
func (s *RedisCircuitStateStore) ListStates(ctx context.Context) ([]CircuitStateRecord, error) {
	if s == nil || s.rds == nil {
		return nil, nil
	}
	all, err := s.rds.HgetallCtx(ctx, redisCircuitHashKey)
	if err != nil {
		return nil, err
	}
	out := make([]CircuitStateRecord, 0, len(all))
	for _, raw := range all {
		var rec CircuitStateRecord
		if json.Unmarshal([]byte(raw), &rec) == nil {
			out = append(out, rec)
		}
	}
	return out, nil
}

// SyncFromStore 刷新共享状态，保留本机滑窗以及 Redis 故障时的本地裁决。
func (cb *CircuitBreaker) SyncFromStore(ctx context.Context) error {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	if cb.store == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	recs, err := cb.store.ListStates(ctx)
	if err != nil {
		return err
	}
	active := make(map[circuitKey]bool, len(recs))
	for _, rec := range recs {
		if rec.State != CircuitOpen && rec.State != CircuitHalfOpen {
			continue
		}
		key := makeCircuitKey(rec.BizType, rec.ChannelCode, rec.AccountID, rec.MethodCode, rec.Currency)
		active[key] = true
		cb.applySharedRecord(key, &rec)
	}
	for key, b := range cb.buckets {
		if b.shared && !active[key] {
			cb.applySharedRecord(key, nil)
		}
	}
	return nil
}

func (cb *CircuitBreaker) refreshSharedKey(key circuitKey) {
	if cb.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	cb.loadSharedKey(ctx, key)
}

func (cb *CircuitBreaker) loadSharedKey(ctx context.Context, key circuitKey) {
	var rec *CircuitStateRecord
	var err error
	if key.methodCode == "" && key.currency == "" {
		rec, err = cb.store.LoadState(ctx, key.bizType, key.channelCode, key.accountID)
	} else if store, ok := cb.store.(DimensionalCircuitStateStore); ok {
		rec, err = store.LoadDimensionState(ctx, key.bizType, key.channelCode, key.accountID, key.methodCode, key.currency)
	} else {
		return
	}
	if err == nil {
		cb.applySharedRecord(key, rec)
	}
}

func (cb *CircuitBreaker) persistState(key circuitKey, b *circuitBucket) {
	if cb.store == nil {
		return
	}
	store, dimensional := cb.store.(DimensionalCircuitStateStore)
	exact := key.methodCode != "" || key.currency != ""
	if exact && !dimensional {
		return // 旧后端不能区分同一 MID 的四维键。
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if b.state == CircuitClosed {
		var err error
		if exact {
			err = store.DeleteDimensionState(ctx, key.bizType, key.channelCode, key.accountID, key.methodCode, key.currency)
		} else {
			err = cb.store.DeleteState(ctx, key.bizType, key.channelCode, key.accountID)
		}
		if err == nil {
			b.shared = false
		}
		return
	}
	rec := CircuitStateRecord{
		BizType: key.bizType, ChannelCode: key.channelCode, AccountID: key.accountID,
		MethodCode: key.methodCode, Currency: key.currency, State: b.state, RuleCode: b.ruleCode,
		ActionType: b.actionType, DegradeWeight: b.degradeWeight, Reason: b.reason,
		AutoRecover: b.autoRecover, NotifyEnabled: b.notifyEnabled, HalfOpenTarget: b.halfOpenTarget,
		ConsecFails: b.consecFails, RecoverRate: b.recoverRate, CooldownSeconds: b.cooldownSeconds,
		StateChangedAt: b.stateChangedAt.UnixNano(),
	}
	if !b.openedAt.IsZero() {
		rec.OpenedAt = b.openedAt.Unix()
	}
	if !b.cooldownUntil.IsZero() {
		// 旧副本以秒读取，向上取整避免到期前放行。
		rec.CooldownUntil = b.cooldownUntil.Unix()
		if b.cooldownUntil.Nanosecond() != 0 {
			rec.CooldownUntil++
		}
	}
	b.shared = cb.store.SaveState(ctx, rec) == nil
}

func (cb *CircuitBreaker) applySharedRecord(key circuitKey, rec *CircuitStateRecord) {
	if rec == nil || rec.State == CircuitClosed {
		if b := cb.buckets[key]; b != nil && b.shared {
			if key.methodCode == "" && key.currency == "" {
				delete(cb.buckets, key)
			} else {
				b.setState(CircuitClosed, cb.nowFn().UTC(), "共享熔断状态已恢复")
				b.shared = false
			}
		}
		return
	}
	b := cb.getOrCreate(key)
	changedAt := circuitRecordTime(rec.OpenedAt)
	if rec.StateChangedAt != 0 {
		changedAt = time.Unix(0, rec.StateChangedAt).UTC()
	}
	if b.shared && b.state == rec.State && b.stateChangedAt.Equal(changedAt) && b.reason == rec.Reason &&
		b.halfOpenTarget == max(1, rec.HalfOpenTarget) && b.cooldownSeconds == sharedCooldownSeconds(rec) &&
		b.recoverRate.Equal(rec.RecoverRate) {
		return // 轮询未看到迁移时，保留本机探测进度。
	}
	b.state, b.ruleCode, b.reason, b.lastEvent = rec.State, rec.RuleCode, rec.Reason, rec.Reason
	b.actionType, b.degradeWeight = rec.ActionType, rec.DegradeWeight
	b.autoRecover, b.notifyEnabled = rec.AutoRecover, rec.NotifyEnabled
	b.halfOpenTarget, b.cooldownSeconds, b.recoverRate = max(1, rec.HalfOpenTarget), sharedCooldownSeconds(rec), rec.RecoverRate
	b.halfOpenIssued, b.halfOpenDone, b.halfOpenPassed = 0, 0, 0
	b.consecFails = rec.ConsecFails
	b.openedAt, b.cooldownUntil = circuitRecordTime(rec.OpenedAt), circuitRecordTime(rec.CooldownUntil)
	if rec.StateChangedAt != 0 && rec.State == CircuitOpen {
		b.openedAt = changedAt
		b.cooldownUntil = changedAt.Add(boundedCircuitDuration(rec.CooldownSeconds))
	}
	b.updatedAt, b.stateChangedAt, b.shared = changedAt, changedAt, true
}

func sharedCooldownSeconds(rec *CircuitStateRecord) int64 {
	if rec.StateChangedAt != 0 {
		return rec.CooldownSeconds
	}
	if rec.CooldownUntil > rec.OpenedAt && rec.OpenedAt > 0 {
		return rec.CooldownUntil - rec.OpenedAt
	}
	return 300
}

func circuitRecordTime(seconds int64) time.Time {
	if seconds == 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}
