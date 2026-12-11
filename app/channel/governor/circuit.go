package governor

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
)

// 熔断触发模式常量（与 t_channel_circuit_rule.trigger_mode 对齐）。
const (
	CircuitTriggerAny int64 = 1 // 任一启用阈值满足即触发熔断
	CircuitTriggerAll int64 = 2 // 全部启用阈值同时满足才触发熔断
)

// 熔断动作类型常量（与 t_channel_circuit_rule.action_type 对齐）。
const (
	CircuitActionOpen      int64 = 1 // 全量熔断切备通道
	CircuitActionDegrade   int64 = 2 // 降权切量至 DegradeWeight
	CircuitActionAlertOnly int64 = 3 // 仅告警不切量
)

// CircuitState 表示单个通道/子商户账号当前的熔断器状态。
type CircuitState string

const (
	CircuitClosed   CircuitState = "CLOSED"    // 正常放行
	CircuitOpen     CircuitState = "OPEN"      // 已熔断（按 ActionType 跳过、降权或仅告警）
	CircuitHalfOpen CircuitState = "HALF_OPEN" // 冷却到期后的半开探活状态
)

// CircuitRuleSpec 描述一条启用中的通道自动熔断规则（对应 t_channel_circuit_rule）。
type CircuitRuleSpec struct {
	RuleCode         string
	RuleName         string
	BizType          int64           // 1:代收; 2:代付
	ChannelCode      string          // 空串表示全局默认规则
	ChannelAccountID int64           // 0 表示通道级，>0 表示指定 MID 账号级
	WindowSeconds    int64           // 滑动统计窗口秒数（默认 300）
	MinRequests      int64           // 窗口内最小样本数（默认 20）
	MinSuccessRate   decimal.Decimal // 成功率下限阈值（0~1，<=0 表示不启用）
	MaxConsecFails   int64           // 连续失败上限（<=0 表示不启用）
	MaxAvgLatencyMs  int64           // 平均耗时上限 ms（<=0 表示不启用）
	TriggerMode      int64           // 1:任一阈值满足; 2:全部启用阈值满足
	ActionType       int64           // 1:全量熔断; 2:降权; 3:仅告警
	DegradeWeight    int64           // 降权临时权重
	CooldownSeconds  int64           // 熔断冷却时长（秒）
	HalfOpenProbes   int64           // 半开探活放行笔数
	AutoRecover      bool            // 是否允许半开探活全部成功后自动恢复
	NotifyEnabled    bool            // 状态切换时是否触发运维群告警
}

// CircuitDecision 表示选路阶段对单个通道/账号评估熔断状态后的裁决结果。
type CircuitDecision struct {
	State         CircuitState
	Blocked       bool               // true 表示当前调用应跳过该候选账号
	DegradeWeight *int64             // 非 nil 时表示当前处于降权熔断状态
	RuleCode      string
	Reason        string
	Transition    *CircuitTransition // 冷却到期自动切入 HALF_OPEN 时附带迁移事件（便于审计落库）
}

// CircuitTransition 表示一次调用结果上报或人工恢复触发的熔断状态迁移事件（用于审计日志与 Outbox 告警）。
type CircuitTransition struct {
	Changed       bool
	FromState     CircuitState
	ToState       CircuitState
	BizType       int64
	ChannelCode   string
	AccountID     int64
	RuleCode      string
	ActionType    int64
	Reason        string
	NotifyEnabled bool
	SuccessRate   decimal.Decimal
	AvgLatencyMs  int64
	ConsecFails   int64
	SampleCount   int64
}

// CircuitStatusSnapshot 描述单个通道账号当前的熔断器观测快照。
type CircuitStatusSnapshot struct {
	BizType           int64
	ChannelCode       string
	AccountID         int64
	State             CircuitState
	RuleCode          string
	ActionType        int64
	DegradeWeight     int64
	Reason            string
	ConsecFails       int64
	SampleCount       int64
	SuccessRate       decimal.Decimal
	AvgLatencyMs      int64
	OpenedAt          *time.Time
	CooldownUntil     *time.Time
	CooldownRemainSec int64
	HalfOpenPassed    int64
	HalfOpenTarget    int64
}

type circuitSample struct {
	at        time.Time
	success   bool
	latencyMs int64
}

type circuitKey struct {
	bizType     int64
	channelCode string
	accountID   int64
}

type circuitBucket struct {
	state          CircuitState
	ruleCode       string
	actionType     int64
	degradeWeight  int64
	autoRecover    bool
	notifyEnabled  bool
	reason         string
	openedAt       time.Time
	cooldownUntil  time.Time
	halfOpenTarget int64
	halfOpenIssued int64
	halfOpenPassed int64
	consecFails    int64
	samples        []circuitSample
}

// CircuitBreaker 维护多通道、多账号的并发安全滑动窗口熔断状态机（全链路零 float64），
// 支持可选接入 Redis CircuitStateStore 实现多副本共享 OPEN / HALF_OPEN 熔断状态。
type CircuitBreaker struct {
	mu      sync.Mutex
	buckets map[circuitKey]*circuitBucket
	nowFn   func() time.Time
	store   CircuitStateStore
}

// SetStateStore 注入分布式熔断状态存储（如 Redis Hash），启用后熔断开关与人工切换将在多副本间共享。
func (cb *CircuitBreaker) SetStateStore(store CircuitStateStore) {
	if cb == nil {
		return
	}
	cb.mu.Lock()
	cb.store = store
	cb.mu.Unlock()
}

// NewCircuitBreaker 创建并发安全的通道滑动窗口熔断器实例。
func NewCircuitBreaker(nowFn func() time.Time) *CircuitBreaker {
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &CircuitBreaker{
		buckets: make(map[circuitKey]*circuitBucket),
		nowFn:   nowFn,
	}
}

// ValidateCircuitRuleSpec 校验熔断规则配置合法性。
func ValidateCircuitRuleSpec(r CircuitRuleSpec) error {
	if r.BizType != 1 && r.BizType != 2 {
		return fmt.Errorf("governor: circuit rule biz_type must be 1 or 2")
	}
	if r.WindowSeconds <= 0 {
		return fmt.Errorf("governor: window_seconds must be positive")
	}
	if r.MinSuccessRate.IsNegative() || r.MinSuccessRate.GreaterThan(decimal.NewFromInt(1)) {
		return fmt.Errorf("governor: min_success_rate must be between 0 and 1")
	}
	if r.TriggerMode != CircuitTriggerAny && r.TriggerMode != CircuitTriggerAll {
		return fmt.Errorf("governor: trigger_mode must be 1 or 2")
	}
	if r.ActionType < CircuitActionOpen || r.ActionType > CircuitActionAlertOnly {
		return fmt.Errorf("governor: action_type must be 1, 2, or 3")
	}
	if r.CooldownSeconds <= 0 {
		return fmt.Errorf("governor: cooldown_seconds must be positive")
	}
	return nil
}

// MatchCircuitRule 按最精准优先级匹配生效熔断规则：指定 MID 账号 > 指定通道 > 全局默认。
func MatchCircuitRule(rules []CircuitRuleSpec, bizType int64, channelCode string, accountID int64) *CircuitRuleSpec {
	ch := strings.ToUpper(strings.TrimSpace(channelCode))
	var best *CircuitRuleSpec
	bestScore := -1
	for i := range rules {
		r := &rules[i]
		if r.BizType != bizType {
			continue
		}
		rCh := strings.ToUpper(strings.TrimSpace(r.ChannelCode))
		score := -1
		switch {
		case r.ChannelAccountID > 0 && accountID > 0 && r.ChannelAccountID == accountID && (rCh == "" || rCh == ch):
			score = 3
		case r.ChannelAccountID == 0 && rCh != "" && rCh == ch:
			score = 2
		case r.ChannelAccountID == 0 && rCh == "":
			score = 1
		}
		if score > bestScore {
			bestScore = score
			best = r
		}
	}
	return best
}

// Evaluate 在选路阶段检查指定账号是否被熔断拦截、降权或放行半开探活。
func (cb *CircuitBreaker) Evaluate(bizType int64, channelCode string, accountID int64) CircuitDecision {
	now := cb.nowFn().UTC()
	key := makeCircuitKey(bizType, channelCode, accountID)

	cb.mu.Lock()
	defer cb.mu.Unlock()

	b, ok := cb.buckets[key]
	if (!ok || b.state == CircuitClosed) && cb.store != nil {
		// 本地无活跃熔断时回查分布式存储，及时感知其他副本触发的 OPEN/HALF_OPEN 状态
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		rec, loadErr := cb.store.LoadState(ctx, key.bizType, key.channelCode, key.accountID)
		cancel()
		if loadErr == nil && rec != nil && rec.State != CircuitClosed {
			if b == nil {
				b = &circuitBucket{}
				cb.buckets[key] = b
			}
			applySharedRecordToBucket(rec, b)
			ok = true
		}
	}
	if !ok || b.state == CircuitClosed {
		return CircuitDecision{State: CircuitClosed}
	}

	// 若处于 OPEN 状态且冷却时长已过，且允许自动探活恢复，则自动切入 HALF_OPEN 并输出迁移事件
	var transition *CircuitTransition
	if b.state == CircuitOpen && b.autoRecover && !now.Before(b.cooldownUntil) {
		b.state = CircuitHalfOpen
		b.halfOpenIssued = 0
		b.halfOpenPassed = 0
		cb.saveSharedStateAsync(key, b)
		total, _, avgLat, succRate := computeWindowStats(b.samples)
		transition = &CircuitTransition{
			Changed:       true,
			FromState:     CircuitOpen,
			ToState:       CircuitHalfOpen,
			BizType:       bizType,
			ChannelCode:   channelCode,
			AccountID:     accountID,
			RuleCode:      b.ruleCode,
			ActionType:    b.actionType,
			Reason:        "cooldown expired, entering half-open probe",
			NotifyEnabled: b.notifyEnabled,
			SuccessRate:   succRate,
			AvgLatencyMs:  avgLat,
			ConsecFails:   b.consecFails,
			SampleCount:   total,
		}
	}

	switch b.state {
	case CircuitOpen:
		switch b.actionType {
		case CircuitActionOpen:
			return CircuitDecision{
				State:    CircuitOpen,
				Blocked:  true,
				RuleCode: b.ruleCode,
				Reason:   b.reason,
			}
		case CircuitActionDegrade:
			w := b.degradeWeight
			return CircuitDecision{
				State:         CircuitOpen,
				DegradeWeight: &w,
				RuleCode:      b.ruleCode,
				Reason:        b.reason,
			}
		default: // CircuitActionAlertOnly 仅告警不切量
			return CircuitDecision{
				State:    CircuitOpen,
				RuleCode: b.ruleCode,
				Reason:   b.reason,
			}
		}

	case CircuitHalfOpen:
		// 半开状态仅放行限定笔数探活请求，超出探活配额的并发请求继续走备通道（降权/仅告警模式除外）
		if b.actionType == CircuitActionOpen {
			target := b.halfOpenTarget
			if target <= 0 {
				target = 1
			}
			if b.halfOpenIssued >= target {
				return CircuitDecision{
					State:      CircuitHalfOpen,
					Blocked:    true,
					RuleCode:   b.ruleCode,
					Reason:     "half-open probe quota exhausted",
					Transition: transition,
				}
			}
			b.halfOpenIssued++
			return CircuitDecision{
				State:      CircuitHalfOpen,
				RuleCode:   b.ruleCode,
				Reason:     "half-open probe allowed",
				Transition: transition,
			}
		}
		if b.actionType == CircuitActionDegrade {
			w := b.degradeWeight
			return CircuitDecision{
				State:         CircuitHalfOpen,
				DegradeWeight: &w,
				RuleCode:      b.ruleCode,
				Reason:        b.reason,
				Transition:    transition,
			}
		}
		return CircuitDecision{State: CircuitHalfOpen, RuleCode: b.ruleCode, Reason: b.reason, Transition: transition}

	default:
		return CircuitDecision{State: CircuitClosed}
	}
}

// RecordOutcome 上报一次上游通道调用结果（success=true 表示通道通信/受理正常，false 表示通道级失败或超时），
// 实时评估滑动窗口阈值并驱动状态机流转（CLOSED -> OPEN -> HALF_OPEN -> CLOSED）。
func (cb *CircuitBreaker) RecordOutcome(
	bizType int64,
	channelCode string,
	accountID int64,
	success bool,
	latencyMs int64,
	rules []CircuitRuleSpec,
) CircuitTransition {
	rule := MatchCircuitRule(rules, bizType, channelCode, accountID)
	if rule == nil {
		return CircuitTransition{}
	}

	now := cb.nowFn().UTC()
	key := makeCircuitKey(bizType, channelCode, accountID)
	windowSec := rule.WindowSeconds
	if windowSec <= 0 {
		windowSec = 300
	}
	cooldownSec := rule.CooldownSeconds
	if cooldownSec <= 0 {
		cooldownSec = 300
	}
	probes := rule.HalfOpenProbes
	if probes <= 0 {
		probes = 3
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	b, ok := cb.buckets[key]
	if !ok {
		b = &circuitBucket{state: CircuitClosed}
		cb.buckets[key] = b
	}

	// 1. 维护连续失败数并写入滑动窗口样本，同时裁剪过期样本
	if success {
		b.consecFails = 0
	} else {
		b.consecFails++
	}
	if latencyMs < 0 {
		latencyMs = 0
	}
	b.samples = append(b.samples, circuitSample{at: now, success: success, latencyMs: latencyMs})
	cutoff := now.Add(-time.Duration(windowSec) * time.Second)
	pruneIdx := 0
	for pruneIdx < len(b.samples) && b.samples[pruneIdx].at.Before(cutoff) {
		pruneIdx++
	}
	if pruneIdx > 0 {
		b.samples = append([]circuitSample(nil), b.samples[pruneIdx:]...)
	}

	total, succCnt, avgLatMs, succRate := computeWindowStats(b.samples)

	// 若 OPEN 且已过冷却期，收到新样本前先感知进入 HALF_OPEN
	if b.state == CircuitOpen && b.autoRecover && !now.Before(b.cooldownUntil) {
		b.state = CircuitHalfOpen
		b.halfOpenIssued = 0
		b.halfOpenPassed = 0
	}

	// 2. HALF_OPEN 探活流转：探活失败立即重开熔断；连续成功达标则自动恢复 CLOSED
	if b.state == CircuitHalfOpen {
		if !success {
			from := b.state
			b.state = CircuitOpen
			b.openedAt = now
			b.cooldownUntil = now.Add(time.Duration(cooldownSec) * time.Second)
			b.halfOpenIssued = 0
			b.halfOpenPassed = 0
			b.reason = "half-open probe failed"
			cb.saveSharedStateAsync(key, b)
			return CircuitTransition{
				Changed:       true,
				FromState:     from,
				ToState:       CircuitOpen,
				BizType:       bizType,
				ChannelCode:   channelCode,
				AccountID:     accountID,
				RuleCode:      rule.RuleCode,
				ActionType:    rule.ActionType,
				Reason:        b.reason,
				NotifyEnabled: rule.NotifyEnabled,
				SuccessRate:   succRate,
				AvgLatencyMs:  avgLatMs,
				ConsecFails:   b.consecFails,
				SampleCount:   total,
			}
		}
		b.halfOpenPassed++
		if b.autoRecover && b.halfOpenPassed >= probes {
			from := b.state
			b.state = CircuitClosed
			b.reason = "half-open probes succeeded"
			b.consecFails = 0
			b.halfOpenIssued = 0
			b.halfOpenPassed = 0
			b.samples = nil // 恢复后重置旧窗口样本，避免历史失败立刻再次触发熔断
			cb.deleteSharedState(key)
			return CircuitTransition{
				Changed:       true,
				FromState:     from,
				ToState:       CircuitClosed,
				BizType:       bizType,
				ChannelCode:   channelCode,
				AccountID:     accountID,
				RuleCode:      rule.RuleCode,
				ActionType:    rule.ActionType,
				Reason:        b.reason,
				NotifyEnabled: rule.NotifyEnabled,
				SuccessRate:   succRate,
				AvgLatencyMs:  avgLatMs,
				ConsecFails:   0,
				SampleCount:   total,
			}
		}
		return CircuitTransition{}
	}

	// 3. 处于 OPEN 冷却期内不重复触发状态迁移
	if b.state == CircuitOpen {
		return CircuitTransition{}
	}

	// 4. CLOSED 状态下按规则评估是否触发熔断（零 float64 精确比对）
	tripped, reason := shouldTripCircuit(rule, total, succCnt, avgLatMs, b.consecFails)
	if !tripped {
		return CircuitTransition{}
	}

	b.state = CircuitOpen
	b.ruleCode = rule.RuleCode
	b.actionType = rule.ActionType
	b.degradeWeight = rule.DegradeWeight
	b.autoRecover = rule.AutoRecover
	b.notifyEnabled = rule.NotifyEnabled
	b.reason = reason
	b.openedAt = now
	b.cooldownUntil = now.Add(time.Duration(cooldownSec) * time.Second)
	b.halfOpenTarget = probes
	b.halfOpenIssued = 0
	b.halfOpenPassed = 0
	cb.saveSharedStateAsync(key, b)

	return CircuitTransition{
		Changed:       true,
		FromState:     CircuitClosed,
		ToState:       CircuitOpen,
		BizType:       bizType,
		ChannelCode:   channelCode,
		AccountID:     accountID,
		RuleCode:      rule.RuleCode,
		ActionType:    rule.ActionType,
		Reason:        reason,
		NotifyEnabled: rule.NotifyEnabled,
		SuccessRate:   succRate,
		AvgLatencyMs:  avgLatMs,
		ConsecFails:   b.consecFails,
		SampleCount:   total,
	}
}

// Reset 人工恢复指定通道账号的熔断状态为 CLOSED 并清空滑动窗口，返回状态变更事件。
func (cb *CircuitBreaker) Reset(bizType int64, channelCode string, accountID int64, reason string) CircuitTransition {
	key := makeCircuitKey(bizType, channelCode, accountID)
	cb.mu.Lock()
	defer cb.mu.Unlock()

	b, ok := cb.buckets[key]
	if !ok || b.state == CircuitClosed {
		if cb.store != nil {
			cb.deleteSharedState(key)
		}
		return CircuitTransition{}
	}
	from := b.state
	ruleCode := b.ruleCode
	actType := b.actionType
	notify := b.notifyEnabled
	delete(cb.buckets, key)
	cb.deleteSharedState(key)

	if strings.TrimSpace(reason) == "" {
		reason = "manual circuit reset"
	}
	return CircuitTransition{
		Changed:       true,
		FromState:     from,
		ToState:       CircuitClosed,
		BizType:       bizType,
		ChannelCode:   channelCode,
		AccountID:     accountID,
		RuleCode:      ruleCode,
		ActionType:    actType,
		Reason:        reason,
		NotifyEnabled: notify,
	}
}

// ForceState 运营后台手动切换指定通道/账号的熔断器状态（支持 CLOSED / OPEN / HALF_OPEN），返回状态迁移事件。
func (cb *CircuitBreaker) ForceState(
	bizType int64,
	channelCode string,
	accountID int64,
	targetState CircuitState,
	cooldownSec int64,
	halfOpenProbes int64,
	reason string,
) CircuitTransition {
	if targetState == CircuitClosed {
		return cb.Reset(bizType, channelCode, accountID, reason)
	}
	now := cb.nowFn().UTC()
	key := makeCircuitKey(bizType, channelCode, accountID)
	if cooldownSec <= 0 {
		cooldownSec = 300
	}
	if halfOpenProbes <= 0 {
		halfOpenProbes = 3
	}
	rmk := strings.TrimSpace(reason)

	cb.mu.Lock()
	defer cb.mu.Unlock()

	b, ok := cb.buckets[key]
	prev := CircuitClosed
	if !ok {
		b = &circuitBucket{
			state:       CircuitClosed,
			actionType:  CircuitActionOpen,
			autoRecover: true,
		}
		cb.buckets[key] = b
	} else {
		prev = b.state
	}
	if b.actionType <= 0 {
		b.actionType = CircuitActionOpen
	}
	b.ruleCode = "MANUAL_OVERRIDE"
	b.halfOpenTarget = halfOpenProbes
	b.halfOpenIssued = 0
	b.halfOpenPassed = 0

	switch targetState {
	case CircuitOpen:
		if rmk == "" {
			rmk = "manual circuit open"
		}
		b.state = CircuitOpen
		b.openedAt = now
		b.cooldownUntil = now.Add(time.Duration(cooldownSec) * time.Second)
		b.reason = rmk
	case CircuitHalfOpen:
		if rmk == "" {
			rmk = "manual circuit half-open probe"
		}
		b.state = CircuitHalfOpen
		b.autoRecover = true
		b.cooldownUntil = now
		b.reason = rmk
	default:
		return CircuitTransition{}
	}
	cb.saveSharedStateAsync(key, b)

	total, _, avgLat, rate := computeWindowStats(b.samples)
	return CircuitTransition{
		Changed:       prev != b.state || rmk != "",
		FromState:     prev,
		ToState:       b.state,
		BizType:       bizType,
		ChannelCode:   key.channelCode,
		AccountID:     accountID,
		RuleCode:      b.ruleCode,
		ActionType:    b.actionType,
		Reason:        b.reason,
		NotifyEnabled: true,
		SuccessRate:   rate,
		AvgLatencyMs:  avgLat,
		ConsecFails:   b.consecFails,
		SampleCount:   total,
	}
}

// Snapshot 返回指定通道账号当前的熔断器观测快照。
func (cb *CircuitBreaker) Snapshot(bizType int64, channelCode string, accountID int64) CircuitStatusSnapshot {
	now := cb.nowFn().UTC()
	key := makeCircuitKey(bizType, channelCode, accountID)
	cb.mu.Lock()
	defer cb.mu.Unlock()

	b, ok := cb.buckets[key]
	if !ok {
		return CircuitStatusSnapshot{
			BizType:     bizType,
			ChannelCode: channelCode,
			AccountID:   accountID,
			State:       CircuitClosed,
			SuccessRate: decimal.NewFromInt(1),
		}
	}
	return buildCircuitSnapshot(key, b, now)
}

// ListSnapshots 列出当前熔断器内全部观测中的通道/账号状态快照，支持按业务方向、通道编码与状态过滤。
func (cb *CircuitBreaker) ListSnapshots(bizType int64, channelCode string, stateFilter string) []CircuitStatusSnapshot {
	now := cb.nowFn().UTC()
	chFilter := strings.ToUpper(strings.TrimSpace(channelCode))
	stFilter := strings.ToUpper(strings.TrimSpace(stateFilter))

	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		recs, loadErr := cb.store.ListStates(ctx)
		cancel()
		if loadErr == nil {
			for i := range recs {
				rec := &recs[i]
				k := makeCircuitKey(rec.BizType, rec.ChannelCode, rec.AccountID)
				b, exists := cb.buckets[k]
				if !exists {
					b = &circuitBucket{}
					cb.buckets[k] = b
				}
				applySharedRecordToBucket(rec, b)
			}
		}
	}

	out := make([]CircuitStatusSnapshot, 0, len(cb.buckets))
	for key, b := range cb.buckets {
		if bizType > 0 && key.bizType != bizType {
			continue
		}
		if chFilter != "" && key.channelCode != chFilter {
			continue
		}
		snap := buildCircuitSnapshot(key, b, now)
		if stFilter != "" && string(snap.State) != stFilter {
			continue
		}
		out = append(out, snap)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].BizType != out[j].BizType {
			return out[i].BizType < out[j].BizType
		}
		if out[i].ChannelCode != out[j].ChannelCode {
			return out[i].ChannelCode < out[j].ChannelCode
		}
		return out[i].AccountID < out[j].AccountID
	})
	return out
}

func buildCircuitSnapshot(key circuitKey, b *circuitBucket, now time.Time) CircuitStatusSnapshot {
	total, _, avgLat, rate := computeWindowStats(b.samples)
	effState := b.state
	var remainSec int64
	if !b.cooldownUntil.IsZero() && b.cooldownUntil.After(now) {
		remainSec = int64(b.cooldownUntil.Sub(now).Seconds())
		if remainSec == 0 {
			remainSec = 1
		}
	} else if effState == CircuitOpen && b.autoRecover && !b.cooldownUntil.IsZero() {
		// 冷却时间已到但尚未收到下一笔请求时，看板直接展示即将进入 HALF_OPEN
		effState = CircuitHalfOpen
	}
	snap := CircuitStatusSnapshot{
		BizType:           key.bizType,
		ChannelCode:       key.channelCode,
		AccountID:         key.accountID,
		State:             effState,
		RuleCode:          b.ruleCode,
		ActionType:        b.actionType,
		DegradeWeight:     b.degradeWeight,
		Reason:            b.reason,
		ConsecFails:       b.consecFails,
		SampleCount:       total,
		SuccessRate:       rate,
		AvgLatencyMs:      avgLat,
		CooldownRemainSec: remainSec,
		HalfOpenPassed:    b.halfOpenPassed,
		HalfOpenTarget:    b.halfOpenTarget,
	}
	if !b.openedAt.IsZero() {
		t := b.openedAt
		snap.OpenedAt = &t
	}
	if !b.cooldownUntil.IsZero() {
		t := b.cooldownUntil
		snap.CooldownUntil = &t
	}
	return snap
}

func makeCircuitKey(bizType int64, channelCode string, accountID int64) circuitKey {
	return circuitKey{
		bizType:     bizType,
		channelCode: strings.ToUpper(strings.TrimSpace(channelCode)),
		accountID:   accountID,
	}
}

func computeWindowStats(samples []circuitSample) (total, successCnt, avgLatencyMs int64, successRate decimal.Decimal) {
	total = int64(len(samples))
	if total == 0 {
		return 0, 0, 0, decimal.NewFromInt(1)
	}
	var latSum int64
	for _, s := range samples {
		if s.success {
			successCnt++
		}
		latSum += s.latencyMs
	}
	avgLatencyMs = latSum / total
	successRate = decimal.NewFromInt(successCnt).Div(decimal.NewFromInt(total)).Truncate(4)
	return total, successCnt, avgLatencyMs, successRate
}

// shouldTripCircuit 纯整数与 decimal 评估熔断触发条件（零 float64）。
func shouldTripCircuit(rule *CircuitRuleSpec, total, successCnt, avgLatMs, consecFails int64) (bool, string) {
	enabledCount := 0
	trippedReasons := make([]string, 0, 3)

	// 1. 连续失败笔数阈值：无需等待窗口样本数达到 MinRequests，出现连续雪崩可秒级熔断
	if rule.MaxConsecFails > 0 {
		enabledCount++
		if consecFails >= rule.MaxConsecFails {
			trippedReasons = append(trippedReasons, fmt.Sprintf("consec_fails=%d>=%d", consecFails, rule.MaxConsecFails))
		}
	}

	minReq := rule.MinRequests
	if minReq <= 0 {
		minReq = 1
	}

	// 2. 滑动窗口成功率下限：使用精确交叉乘法 successCnt < MinSuccessRate * total，零浮点误差
	if rule.MinSuccessRate.IsPositive() {
		enabledCount++
		if total >= minReq {
			requiredSuccess := rule.MinSuccessRate.Mul(decimal.NewFromInt(total))
			if decimal.NewFromInt(successCnt).LessThan(requiredSuccess) {
				rate := decimal.NewFromInt(successCnt).Div(decimal.NewFromInt(total)).Truncate(4)
				trippedReasons = append(trippedReasons, fmt.Sprintf("success_rate=%s<%s(samples=%d)", rate.String(), rule.MinSuccessRate.String(), total))
			}
		}
	}

	// 3. 滑动窗口平均响应耗时上限
	if rule.MaxAvgLatencyMs > 0 {
		enabledCount++
		if total >= minReq && avgLatMs >= rule.MaxAvgLatencyMs {
			trippedReasons = append(trippedReasons, fmt.Sprintf("avg_latency_ms=%d>=%d(samples=%d)", avgLatMs, rule.MaxAvgLatencyMs, total))
		}
	}

	if enabledCount == 0 || len(trippedReasons) == 0 {
		return false, ""
	}
	if rule.TriggerMode == CircuitTriggerAll && len(trippedReasons) < enabledCount {
		return false, ""
	}
	return true, strings.Join(trippedReasons, "; ")
}
