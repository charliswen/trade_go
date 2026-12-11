package governor

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	zredis "github.com/zeromicro/go-zero/core/stores/redis"
)

// 限额累计精度缩放倍数（10^4，支持 4 位小数币种如 KWD/BHD，且 int64 上限超过 900 万亿，杜绝浮点精度误差）。
const quotaScaleDigits int32 = 4

// 限额统计作用域常量。
const (
	QuotaScopeAccount = "acct"   // 通道子商户账号（t_channel_account.daily_limit / monthly_limit）
	QuotaScopePolicy  = "policy" // 多主体通道策略（t_merchant_channel_policy.daily_limit / monthly_limit）
	QuotaScopeProduct = "prod"   // 通道产品（t_channel_product.daily_limit）
)

// QuotaStore 抽象日/月限额累加与读取存储（生产接入 Redis 原子 INCRBY，单测/无 Redis 回退内存存储）。
type QuotaStore interface {
	GetUsed(ctx context.Context, key string) (decimal.Decimal, error)
	AddUsed(ctx context.Context, key string, delta decimal.Decimal, ttl time.Duration) (decimal.Decimal, error)
}

// QuotaTracker 提供按通道 IANA 时区自动切日/切月的日限额与月限额检查和实时累计能力。
type QuotaTracker struct {
	store QuotaStore
	nowFn func() time.Time
}

// NewQuotaTracker 创建日/月限额跟踪器（store 为 nil 时自动回退为进程内并发安全 MemoryQuotaStore）。
func NewQuotaTracker(store QuotaStore, nowFn func() time.Time) *QuotaTracker {
	if store == nil {
		store = NewMemoryQuotaStore()
	}
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &QuotaTracker{store: store, nowFn: nowFn}
}

// DayKey 生成指定作用域与目标 ID 在对应时区下的自然日统计 Key。
func (q *QuotaTracker) DayKey(scope string, id int64, timezone string) string {
	loc := loadLocationOrUTC(timezone)
	day := q.nowFn().In(loc).Format("20060102")
	return fmt.Sprintf("ch:quota:day:%s:%d:%s", scope, id, day)
}

// MonthKey 生成指定作用域与目标 ID 在对应时区下的自然月统计 Key。
func (q *QuotaTracker) MonthKey(scope string, id int64, timezone string) string {
	loc := loadLocationOrUTC(timezone)
	mon := q.nowFn().In(loc).Format("200601")
	return fmt.Sprintf("ch:quota:mon:%s:%d:%s", scope, id, mon)
}

// CheckLimits 校验本次请求金额叠加当前已用额度后是否仍在日限额与月限额内；
// 限额 <= 0 表示不限制，底层存储临时异常时返回 (true, err) 由调用方决定告警或降级放行。
func (q *QuotaTracker) CheckLimits(
	ctx context.Context,
	scope string,
	id int64,
	timezone string,
	dailyLimit, monthlyLimit, reqAmount decimal.Decimal,
) (bool, string, error) {
	if q == nil || q.store == nil || id <= 0 {
		return true, "", nil
	}
	if reqAmount.LessThanOrEqual(decimal.Zero) {
		return true, "", nil
	}

	if dailyLimit.IsPositive() {
		used, err := q.store.GetUsed(ctx, q.DayKey(scope, id, timezone))
		if err != nil {
			return true, "", err
		}
		if used.Add(reqAmount).GreaterThan(dailyLimit) {
			return false, fmt.Sprintf("%s:%d daily_limit exceeded (used=%s + req=%s > limit=%s)", scope, id, used.String(), reqAmount.String(), dailyLimit.String()), nil
		}
	}

	if monthlyLimit.IsPositive() {
		used, err := q.store.GetUsed(ctx, q.MonthKey(scope, id, timezone))
		if err != nil {
			return true, "", err
		}
		if used.Add(reqAmount).GreaterThan(monthlyLimit) {
			return false, fmt.Sprintf("%s:%d monthly_limit exceeded (used=%s + req=%s > limit=%s)", scope, id, used.String(), reqAmount.String(), monthlyLimit.String()), nil
		}
	}
	return true, "", nil
}

// GetDailyUsed 查询指定作用域在对应时区下当日累计已用额度（供通道账户列表计算日限额使用率）。
func (q *QuotaTracker) GetDailyUsed(ctx context.Context, scope string, id int64, timezone string) (decimal.Decimal, error) {
	if q == nil || q.store == nil || id <= 0 {
		return decimal.Zero, nil
	}
	return q.store.GetUsed(ctx, q.DayKey(scope, id, timezone))
}

// RecordUsage 累加指定作用域在对应时区下的日/月已用额度（日 Key 保留 48h，月 Key 保留 35 天）。
func (q *QuotaTracker) RecordUsage(ctx context.Context, scope string, id int64, timezone string, amount decimal.Decimal) error {
	if q == nil || q.store == nil || id <= 0 || !amount.IsPositive() {
		return nil
	}
	if _, err := q.store.AddUsed(ctx, q.DayKey(scope, id, timezone), amount, 48*time.Hour); err != nil {
		return err
	}
	if _, err := q.store.AddUsed(ctx, q.MonthKey(scope, id, timezone), amount, 35*24*time.Hour); err != nil {
		return err
	}
	return nil
}

// RedisQuotaStore 基于 go-zero Redis 的原子缩放整数限额存储器（INCRBY + EXPIRE）。
type RedisQuotaStore struct {
	rds *zredis.Redis
}

// NewRedisQuotaStore 创建基于 Redis 的分布式日/月限额存储器。
func NewRedisQuotaStore(rds *zredis.Redis) *RedisQuotaStore {
	return &RedisQuotaStore{rds: rds}
}

// GetUsed 读取当前 Key 对应的已用额度。
func (r *RedisQuotaStore) GetUsed(ctx context.Context, key string) (decimal.Decimal, error) {
	if r == nil || r.rds == nil {
		return decimal.Zero, nil
	}
	raw, err := r.rds.GetCtx(ctx, key)
	if err != nil {
		return decimal.Zero, err
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return decimal.Zero, nil
	}
	scaled, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return decimal.Zero, fmt.Errorf("governor: parse quota value %q: %w", raw, err)
	}
	return decimal.New(scaled, -quotaScaleDigits), nil
}

// AddUsed 原子累加额度并在首次写入时设置过期时间。
func (r *RedisQuotaStore) AddUsed(ctx context.Context, key string, delta decimal.Decimal, ttl time.Duration) (decimal.Decimal, error) {
	if r == nil || r.rds == nil {
		return decimal.Zero, nil
	}
	inc := delta.Shift(quotaScaleDigits).Round(0).IntPart()
	if inc == 0 {
		return r.GetUsed(ctx, key)
	}
	totalScaled, err := r.rds.IncrbyCtx(ctx, key, inc)
	if err != nil {
		return decimal.Zero, err
	}
	if ttl > 0 {
		_ = r.rds.ExpireCtx(ctx, key, int(ttl.Seconds()))
	}
	return decimal.New(totalScaled, -quotaScaleDigits), nil
}

// MemoryQuotaStore 提供并发安全的进程内限额存储（用于单元测试与无 Redis 本地联调）。
type MemoryQuotaStore struct {
	mu    sync.Mutex
	items map[string]memQuotaEntry
}

type memQuotaEntry struct {
	scaled int64
	expAt  time.Time
}

// NewMemoryQuotaStore 创建进程内限额存储器。
func NewMemoryQuotaStore() *MemoryQuotaStore {
	return &MemoryQuotaStore{items: make(map[string]memQuotaEntry)}
}

// GetUsed 读取内存限额计数。
func (m *MemoryQuotaStore) GetUsed(_ context.Context, key string) (decimal.Decimal, error) {
	now := time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	ent, ok := m.items[key]
	if !ok || (!ent.expAt.IsZero() && !ent.expAt.After(now)) {
		return decimal.Zero, nil
	}
	return decimal.New(ent.scaled, -quotaScaleDigits), nil
}

// AddUsed 原子累加内存限额计数。
func (m *MemoryQuotaStore) AddUsed(_ context.Context, key string, delta decimal.Decimal, ttl time.Duration) (decimal.Decimal, error) {
	now := time.Now().UTC()
	inc := delta.Shift(quotaScaleDigits).Round(0).IntPart()
	m.mu.Lock()
	defer m.mu.Unlock()
	ent := m.items[key]
	if !ent.expAt.IsZero() && !ent.expAt.After(now) {
		ent = memQuotaEntry{}
	}
	ent.scaled += inc
	if ttl > 0 {
		ent.expAt = now.Add(ttl)
	}
	m.items[key] = ent
	return decimal.New(ent.scaled, -quotaScaleDigits), nil
}
