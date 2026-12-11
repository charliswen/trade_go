package router

import (
	"context"
	"strconv"
	"strings"
	"time"

	zredis "github.com/zeromicro/go-zero/core/stores/redis"
)

const redisDispatchCounterPrefix = "ch:route:rr:"

// DispatchCounterStore 抽象路由轮询与加权分流的分布式原子计数后端（生产接入 Redis INCR，无 Redis 降级本地内存）。
type DispatchCounterStore interface {
	Incr(ctx context.Context, key string, ttl time.Duration) (uint64, error)
	Get(ctx context.Context, key string) (uint64, error)
}

// RedisDispatchCounterStore 基于 go-zero Redis INCR 实现多副本共享路由轮询/分流游标。
type RedisDispatchCounterStore struct {
	rds *zredis.Redis
}

// NewRedisDispatchCounterStore 创建 Redis 分布式路由调度计数器。
func NewRedisDispatchCounterStore(rds *zredis.Redis) *RedisDispatchCounterStore {
	return &RedisDispatchCounterStore{rds: rds}
}

// Incr 原子自增指定路由键的调度计数并刷新过期时间，返回自增前的 0-based 序号。
func (s *RedisDispatchCounterStore) Incr(ctx context.Context, key string, ttl time.Duration) (uint64, error) {
	if s == nil || s.rds == nil {
		return 0, nil
	}
	rk := redisDispatchCounterPrefix + key
	val, err := s.rds.IncrCtx(ctx, rk)
	if err != nil {
		return 0, err
	}
	if ttl > 0 && val == 1 {
		_ = s.rds.ExpireCtx(ctx, rk, int(ttl.Seconds()))
	}
	if val <= 0 {
		return 0, nil
	}
	return uint64(val - 1), nil
}

// Get 只读查询当前调度计数（供 dryRun 模拟演练无副作用读取）。
func (s *RedisDispatchCounterStore) Get(ctx context.Context, key string) (uint64, error) {
	if s == nil || s.rds == nil {
		return 0, nil
	}
	raw, err := s.rds.GetCtx(ctx, redisDispatchCounterPrefix+key)
	if err != nil {
		if err == zredis.Nil {
			return 0, nil
		}
		return 0, err
	}
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	v, parseErr := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if parseErr != nil {
		return 0, parseErr
	}
	return v, nil
}
