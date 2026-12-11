package governor

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	zredis "github.com/zeromicro/go-zero/core/stores/redis"
)

const redisCircuitHashKey = "ch:circuit:states"

// CircuitStateRecord 为熔断器跨多副本共享的序列化状态记录（不含大体积采样数组，仅同步 OPEN/HALF_OPEN 裁决元数据）。
type CircuitStateRecord struct {
	BizType        int64        `json:"biz_type"`
	ChannelCode    string       `json:"channel_code"`
	AccountID      int64        `json:"account_id"`
	State          CircuitState `json:"state"`
	RuleCode       string       `json:"rule_code"`
	ActionType     int64        `json:"action_type"`
	DegradeWeight  int64        `json:"degrade_weight"`
	AutoRecover    bool         `json:"auto_recover"`
	NotifyEnabled  bool         `json:"notify_enabled"`
	Reason         string       `json:"reason"`
	OpenedAt       int64        `json:"opened_at"`
	CooldownUntil  int64        `json:"cooldown_until"`
	HalfOpenTarget int64        `json:"half_open_target"`
	ConsecFails    int64        `json:"consec_fails"`
}

// CircuitStateStore 抽象多副本共享熔断状态的分布式持久化后端（生产接入 Redis Hash，单测/无 Redis 降级纯内存）。
type CircuitStateStore interface {
	SaveState(ctx context.Context, rec CircuitStateRecord) error
	DeleteState(ctx context.Context, bizType int64, channelCode string, accountID int64) error
	LoadState(ctx context.Context, bizType int64, channelCode string, accountID int64) (*CircuitStateRecord, error)
	ListStates(ctx context.Context) ([]CircuitStateRecord, error)
}

// RedisCircuitStateStore 基于 go-zero Redis Hash 实现多副本实时共享的通道熔断状态存储。
type RedisCircuitStateStore struct {
	rds *zredis.Redis
}

// NewRedisCircuitStateStore 创建 Redis 分布式熔断状态存储器。
func NewRedisCircuitStateStore(rds *zredis.Redis) *RedisCircuitStateStore {
	return &RedisCircuitStateStore{rds: rds}
}

func circuitStoreField(bizType int64, channelCode string, accountID int64) string {
	return fmt.Sprintf("%d:%s:%d", bizType, strings.ToUpper(strings.TrimSpace(channelCode)), accountID)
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
	return s.rds.HsetCtx(ctx, redisCircuitHashKey, circuitStoreField(rec.BizType, rec.ChannelCode, rec.AccountID), string(b))
}

// DeleteState 清除已恢复 CLOSED 的通道熔断记录。
func (s *RedisCircuitStateStore) DeleteState(ctx context.Context, bizType int64, channelCode string, accountID int64) error {
	if s == nil || s.rds == nil {
		return nil
	}
	_, err := s.rds.HdelCtx(ctx, redisCircuitHashKey, circuitStoreField(bizType, channelCode, accountID))
	return err
}

// LoadState 从 Redis Hash 读取单个通道/账号的共享熔断状态（未命中返回 nil, nil）。
func (s *RedisCircuitStateStore) LoadState(ctx context.Context, bizType int64, channelCode string, accountID int64) (*CircuitStateRecord, error) {
	if s == nil || s.rds == nil {
		return nil, nil
	}
	raw, err := s.rds.HgetCtx(ctx, redisCircuitHashKey, circuitStoreField(bizType, channelCode, accountID))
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

func (cb *CircuitBreaker) saveSharedStateAsync(key circuitKey, b *circuitBucket) {
	if cb == nil || cb.store == nil || b == nil {
		return
	}
	rec := CircuitStateRecord{
		BizType:        key.bizType,
		ChannelCode:    key.channelCode,
		AccountID:      key.accountID,
		State:          b.state,
		RuleCode:       b.ruleCode,
		ActionType:     b.actionType,
		DegradeWeight:  b.degradeWeight,
		AutoRecover:    b.autoRecover,
		NotifyEnabled:  b.notifyEnabled,
		Reason:         b.reason,
		HalfOpenTarget: b.halfOpenTarget,
		ConsecFails:    b.consecFails,
	}
	if !b.openedAt.IsZero() {
		rec.OpenedAt = b.openedAt.Unix()
	}
	if !b.cooldownUntil.IsZero() {
		rec.CooldownUntil = b.cooldownUntil.Unix()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_ = cb.store.SaveState(ctx, rec)
}

func (cb *CircuitBreaker) deleteSharedState(key circuitKey) {
	if cb == nil || cb.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_ = cb.store.DeleteState(ctx, key.bizType, key.channelCode, key.accountID)
}

func applySharedRecordToBucket(rec *CircuitStateRecord, b *circuitBucket) {
	if rec == nil || b == nil {
		return
	}
	b.state = rec.State
	b.ruleCode = rec.RuleCode
	b.actionType = rec.ActionType
	b.degradeWeight = rec.DegradeWeight
	b.autoRecover = rec.AutoRecover
	b.notifyEnabled = rec.NotifyEnabled
	b.reason = rec.Reason
	b.halfOpenTarget = rec.HalfOpenTarget
	b.consecFails = rec.ConsecFails
	if rec.OpenedAt > 0 {
		b.openedAt = time.Unix(rec.OpenedAt, 0).UTC()
	}
	if rec.CooldownUntil > 0 {
		b.cooldownUntil = time.Unix(rec.CooldownUntil, 0).UTC()
	}
}
