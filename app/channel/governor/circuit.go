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

// CircuitState 表示指定方向、MID、支付方式及币种当前的熔断器状态。
type CircuitState string

const (
	CircuitClosed   CircuitState = "CLOSED"    // 正常放行
	CircuitOpen     CircuitState = "OPEN"      // 已熔断（按 ActionType 跳过、降权或仅告警）
	CircuitHalfOpen CircuitState = "HALF_OPEN" // 冷却到期后的半开探活状态
)

// CircuitRuleSpec 描述一条启用中的通道自动熔断规则（对应 t_channel_circuit_rule）。
type CircuitRuleSpec struct {
	RuleCode           string
	RuleName           string
	BizType            int64           // 0:通用; 1:代收; 2:代付
	ChannelCode        string          // 空串表示全局默认规则
	ChannelAccountID   int64           // 0 表示通道级，>0 表示指定 MID 账号级
	WindowSeconds      int64           // 滑动统计窗口秒数（默认 300）
	MinRequests        int64           // 窗口内最小样本数（默认 20）
	MinSuccessRate     decimal.Decimal // 成功率下限阈值（0~1，<=0 表示不启用）
	MaxConsecFails     int64           // 连续失败上限（<=0 表示不启用）
	TimeoutThresholdMs int64           // 单笔超时失败阈值（毫秒，0 不启用）
	RecoverRate        decimal.Decimal // 半开恢复成功率下限（0 为全部成功）
	MaxAvgLatencyMs    int64           // 平均耗时上限 ms（<=0 表示不启用）
	TriggerMode        int64           // 1:任一阈值满足; 2:全部启用阈值满足
	ActionType         int64           // 1:全量熔断; 2:降权; 3:仅告警
	DegradeWeight      int64           // 降权临时权重
	CooldownSeconds    int64           // 熔断冷却时长（秒）
	HalfOpenProbes     int64           // 半开探活放行笔数
	AutoRecover        bool            // 是否允许半开探活达标后自动恢复
	NotifyEnabled      bool            // 状态切换时是否触发运维群告警
}

// CircuitDecision 表示选路阶段对单个通道/账号评估熔断状态后的裁决结果。
type CircuitDecision struct {
	State         CircuitState
	ProbeLimited  bool   // 半开全量熔断按笔数限流
	Blocked       bool   // true 表示当前调用应跳过该候选账号
	DegradeWeight *int64 // 非 nil 时表示当前处于降权熔断状态
	RuleCode      string
	Reason        string
	Transition    *CircuitTransition // 本次放行时实际进入半开的事件
}

// CircuitTransition 表示一次调用结果上报或人工恢复触发的熔断状态迁移事件（用于审计日志与 Outbox 告警）。
type CircuitTransition struct {
	EnteredHalfOpen *CircuitTransition // 同一笔反馈先结束冷却、随后立即恢复或重新熔断。
	Changed         bool
	FromState       CircuitState
	ToState         CircuitState
	BizType         int64
	ChannelCode     string
	AccountID       int64
	MethodCode      string
	Currency        string
	RuleCode        string
	ActionType      int64
	Reason          string
	NotifyEnabled   bool
	SuccessRate     decimal.Decimal
	AvgLatencyMs    int64
	ConsecFails     int64
	SampleCount     int64
}

// CircuitStatusSnapshot 描述单个通道账号当前的熔断器观测快照。
type CircuitStatusSnapshot struct {
	BizType           int64
	ChannelCode       string
	AccountID         int64
	MethodCode        string
	Currency          string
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
	HalfOpenPassed    int64
	HalfOpenDone      int64
	HalfOpenTotal     int64
	CooldownLeftSec   int64
	CooldownRemainSec int64 // 旧看板读取的冷却剩余秒数
	HalfOpenTarget    int64 // 旧看板读取的半开目标笔数
	SuccessCount      int64
	LastEvent         string
	UpdatedAt         time.Time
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
	methodCode  string
	currency    string
}

type circuitBucket struct {
	state           CircuitState
	ruleCode        string
	actionType      int64
	degradeWeight   int64
	autoRecover     bool
	notifyEnabled   bool
	reason          string
	openedAt        time.Time
	cooldownUntil   time.Time
	halfOpenTarget  int64
	halfOpenIssued  int64
	halfOpenPassed  int64
	halfOpenDone    int64
	windowSeconds   int64
	cooldownSeconds int64
	recoverRate     decimal.Decimal
	updatedAt       time.Time
	lastEvent       string
	consecFails     int64
	samples         []circuitSample
	stateChangedAt  time.Time
	shared          bool // 当前状态曾成功写入或从共享存储加载
}

// CircuitBreaker 维护多通道、多账号的并发安全滑动窗口熔断状态机（全链路零 float64）。
type CircuitBreaker struct {
	mu      sync.Mutex
	buckets map[circuitKey]*circuitBucket
	nowFn   func() time.Time
	store   CircuitStateStore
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

// SetStateStore 注入共享状态存储，不同步滑窗样本。
func (cb *CircuitBreaker) SetStateStore(store CircuitStateStore) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.store = store
}

// ValidateCircuitRuleSpec 校验熔断规则配置合法性。
func ValidateCircuitRuleSpec(r CircuitRuleSpec) error {
	if r.BizType < 0 || r.BizType > 2 {
		return fmt.Errorf("governor: circuit rule biz_type must be 0, 1 or 2")
	}
	if r.BizType == 0 && (strings.TrimSpace(r.ChannelCode) != "" || r.ChannelAccountID != 0) {
		return fmt.Errorf("governor: biz_type 0 is only allowed for global rules")
	}
	if r.TimeoutThresholdMs < 0 {
		return fmt.Errorf("governor: timeout_threshold_ms must be nonnegative")
	}
	if r.RecoverRate.IsNegative() || r.RecoverRate.GreaterThan(decimal.NewFromInt(1)) {
		return fmt.Errorf("governor: recover_rate must be between 0 and 1")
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

// MatchCircuitRule 优先匹配指定方向的 MID、通道、全局规则，最后回退到通用全局规则。
func MatchCircuitRule(rules []CircuitRuleSpec, bizType int64, channelCode string, accountID int64) *CircuitRuleSpec {
	ch := normalizeCircuitDimension(channelCode)
	var best *CircuitRuleSpec
	bestScore := 0
	for i := range rules {
		r := &rules[i]
		rCh := normalizeCircuitDimension(r.ChannelCode)
		score := 0
		switch {
		case r.BizType == 0 && rCh == "" && r.ChannelAccountID == 0:
			score = 1
		case r.BizType != bizType || r.BizType == 0:
			continue
		case r.ChannelAccountID > 0 && r.ChannelAccountID == accountID && (rCh == "" || rCh == ch):
			score = 4
		case r.ChannelAccountID == 0 && rCh != "" && rCh == ch:
			score = 3
		case r.ChannelAccountID == 0 && rCh == "":
			score = 2
		}
		if score > bestScore {
			bestScore, best = score, r
		}
	}
	return best
}

// Evaluate 检查熔断裁决，并在放行时占用一次半开探活名额。
func (cb *CircuitBreaker) Evaluate(bizType int64, channelCode string, accountID int64, dimensions ...string) CircuitDecision {
	key := circuitKeyForDimensions(bizType, channelCode, accountID, dimensions)
	cb.mu.Lock()
	defer cb.mu.Unlock()

	key, b := cb.activeBucket(key, true)
	if b == nil || b.state == CircuitClosed {
		return CircuitDecision{State: CircuitClosed}
	}
	now := cb.nowFn().UTC()
	var transition *CircuitTransition
	if b.visibleState(now) == CircuitHalfOpen && b.state == CircuitOpen {
		b.setState(CircuitHalfOpen, now, "冷却结束，开始半开探测")
		tr := b.transition(key, CircuitOpen, now)
		transition = &tr
		cb.persistState(key, b)
	}
	d := b.decision(now)
	d.Transition = transition
	if b.state == CircuitHalfOpen && b.actionType == CircuitActionOpen && !d.Blocked {
		b.halfOpenIssued++
	}
	return d
}

// Inspect 返回选路预览，不修改状态或消耗半开名额。
func (cb *CircuitBreaker) Inspect(bizType int64, channelCode string, accountID int64, dimensions ...string) CircuitDecision {
	key := circuitKeyForDimensions(bizType, channelCode, accountID, dimensions)
	cb.mu.Lock()
	defer cb.mu.Unlock()
	if _, b := cb.activeBucket(key, false); b != nil {
		return b.decision(cb.nowFn().UTC())
	}
	return CircuitDecision{State: CircuitClosed}
}

func (b *circuitBucket) decision(now time.Time) CircuitDecision {
	state := b.visibleState(now)
	if state == CircuitClosed {
		return CircuitDecision{State: state}
	}
	d := CircuitDecision{State: state, RuleCode: b.ruleCode, Reason: b.reason}
	switch b.actionType {
	case CircuitActionOpen:
		d.ProbeLimited = state == CircuitHalfOpen
		if state == CircuitOpen {
			d.Blocked = true
		} else if b.state == CircuitHalfOpen && b.halfOpenIssued >= b.halfOpenTarget {
			d.Blocked, d.Reason = true, "半开探测名额已用完"
		} else {
			d.Reason = "允许半开探测"
		}
	case CircuitActionDegrade:
		w := b.degradeWeight
		d.DegradeWeight = &w
	}
	return d
}

// RecordOutcome 将上游调用结果记入滑窗，按超时阈值、异常率或探测结果推进状态机。
func (cb *CircuitBreaker) RecordOutcome(bizType int64, channelCode string, accountID int64, args ...any) CircuitTransition {
	var method, currency string
	if len(args) == 5 {
		method, _ = args[0].(string)
		currency, _ = args[1].(string)
		args = args[2:]
	}
	if len(args) != 3 {
		return CircuitTransition{}
	}
	success, ok := args[0].(bool)
	rules, rulesOK := args[2].([]CircuitRuleSpec)
	if !ok || (!rulesOK && args[2] != nil) {
		return CircuitTransition{}
	}
	var latency int64
	switch ms := args[1].(type) {
	case int:
		latency = int64(ms)
	case int64:
		latency = ms
	default:
		return CircuitTransition{}
	}
	return cb.RecordOutcomeForDimensions(bizType, channelCode, accountID, method, currency, success, latency, rules)
}

// RecordOutcomeForDimensions 是交易链路的类型安全四维反馈入口。
func (cb *CircuitBreaker) RecordOutcomeForDimensions(bizType int64, channelCode string, accountID int64, methodCode, currency string,
	success bool, latencyMs int64, rules []CircuitRuleSpec) (result CircuitTransition) {
	rule := MatchCircuitRule(rules, bizType, channelCode, accountID)
	key := makeCircuitKey(bizType, channelCode, accountID, methodCode, currency)
	cb.mu.Lock()
	defer cb.mu.Unlock()

	key, _ = cb.activeBucket(key, true)
	b := cb.getOrCreate(key)
	defer func() {
		if result.Changed {
			cb.persistState(key, b)
		}
	}()
	now := cb.nowFn().UTC()
	// 选路与反馈可能落在不同副本，反馈也能结束本机的自动冷却。
	if b.state == CircuitOpen && b.visibleState(now) == CircuitHalfOpen {
		b.setState(CircuitHalfOpen, now, "冷却结束，开始半开探测")
		entered := b.transition(key, CircuitOpen, now)
		defer func() {
			if result.Changed {
				result.EnteredHalfOpen = &entered
			} else {
				result = entered
			}
		}()
	}
	if rule != nil {
		b.windowSeconds = rule.WindowSeconds
	}
	timedOut := rule != nil && rule.TimeoutThresholdMs > 0 && latencyMs >= rule.TimeoutThresholdMs
	if timedOut {
		success = false
	}
	if success {
		b.consecFails = 0
	} else {
		b.consecFails++
	}
	b.updatedAt = now
	b.samples = append(b.windowSamples(now), circuitSample{at: now, success: success, latencyMs: max(0, latencyMs)})

	switch b.state {
	case CircuitOpen:
		return CircuitTransition{}
	case CircuitHalfOpen:
		// 降权和仅告警不限制进入流量，但恢复只取本轮目标笔数。
		if b.halfOpenDone >= b.halfOpenTarget {
			return CircuitTransition{}
		}
		b.halfOpenDone++
		if success {
			b.halfOpenPassed++
		}
		b.lastEvent = fmt.Sprintf("半开探测 %d/%d 笔，成功 %d 笔", b.halfOpenDone, b.halfOpenTarget, b.halfOpenPassed)
		strict := !b.recoverRate.IsPositive() || b.recoverRate.GreaterThanOrEqual(decimal.NewFromInt(1))
		if !(strict && !success) && b.halfOpenDone < b.halfOpenTarget {
			return CircuitTransition{}
		}
		passed := success && strict
		if !strict {
			passed = decimal.NewFromInt(b.halfOpenPassed).GreaterThanOrEqual(b.recoverRate.Mul(decimal.NewFromInt(b.halfOpenDone)))
		}
		if !passed {
			reason := b.lastEvent + "，未达恢复阈值"
			if timedOut {
				reason += "（单笔上游响应超时）"
			}
			b.setState(CircuitOpen, now, reason)
			return b.transition(key, CircuitHalfOpen, now)
		}
		if b.autoRecover {
			return b.close(key, now, b.lastEvent+"，自动恢复")
		}
	default:
		if rule == nil {
			return CircuitTransition{}
		}
		total, count, avg, _ := computeWindowStats(b.samples)
		if tripped, reason := shouldTripCircuit(rule, total, count, avg, b.consecFails); tripped {
			if timedOut {
				reason = fmt.Sprintf("单笔上游响应超时 %dms ≥ %dms：%s", latencyMs, rule.TimeoutThresholdMs, reason)
			}
			b.ruleCode, b.actionType, b.degradeWeight = rule.RuleCode, rule.ActionType, rule.DegradeWeight
			b.autoRecover, b.notifyEnabled = rule.AutoRecover, rule.NotifyEnabled
			b.cooldownSeconds = rule.CooldownSeconds
			if b.cooldownSeconds <= 0 {
				b.cooldownSeconds = 300
			}
			b.halfOpenTarget = rule.HalfOpenProbes
			if b.halfOpenTarget <= 0 {
				b.halfOpenTarget = 3
			}
			b.recoverRate = rule.RecoverRate
			b.setState(CircuitOpen, now, reason)
			return b.transition(key, CircuitClosed, now)
		}
	}
	return CircuitTransition{}
}

// SetState 人工切换指定四维 bucket，恢复时丢弃旧样本但保留操作说明。
func (cb *CircuitBreaker) SetState(bizType int64, channelCode string, accountID int64, methodCode, currency string,
	targetState CircuitState, cooldownSec, halfOpenProbes int64, recoverRate decimal.Decimal, reason string) CircuitTransition {
	return cb.setState(bizType, channelCode, accountID, methodCode, currency, targetState, cooldownSec, halfOpenProbes, recoverRate, reason, true)
}

// ForceState 保留旧版通道/MID 手动覆盖，带方式与币种时只覆盖该四维状态。
func (cb *CircuitBreaker) ForceState(bizType int64, channelCode string, accountID int64, target CircuitState,
	cooldownSec, halfOpenProbes int64, reason string, dimensions ...string) CircuitTransition {
	key := circuitKeyForDimensions(bizType, channelCode, accountID, dimensions)
	if cooldownSec <= 0 {
		cooldownSec = 300
	}
	if halfOpenProbes <= 0 {
		halfOpenProbes = 3
	}
	return cb.SetState(bizType, channelCode, accountID, key.methodCode, key.currency, target, cooldownSec, halfOpenProbes, decimal.Zero, strings.TrimSpace(reason))
}

func (cb *CircuitBreaker) setState(bizType int64, channelCode string, accountID int64, methodCode, currency string,
	targetState CircuitState, cooldownSec, halfOpenProbes int64, recoverRate decimal.Decimal, reason string, persist bool) CircuitTransition {
	key := makeCircuitKey(bizType, channelCode, accountID, methodCode, currency)
	cb.mu.Lock()
	defer cb.mu.Unlock()
	if targetState != CircuitOpen && targetState != CircuitHalfOpen && targetState != CircuitClosed {
		return CircuitTransition{}
	}
	if persist {
		cb.refreshSharedKey(key)
	}
	b := cb.getOrCreate(key)
	if persist {
		defer cb.persistState(key, b)
	}
	now := cb.nowFn().UTC()
	if targetState == CircuitClosed {
		tr := b.close(key, now, reason)
		if key.methodCode == "" && key.currency == "" {
			delete(cb.buckets, key)
		}
		return tr
	}
	from := b.visibleState(now)
	b.ruleCode, b.actionType, b.degradeWeight = "", CircuitActionOpen, 0
	if key.methodCode == "" && key.currency == "" {
		b.ruleCode = "MANUAL_OVERRIDE"
	}
	b.cooldownSeconds, b.halfOpenTarget = max(0, cooldownSec), max(1, halfOpenProbes)
	b.autoRecover, b.notifyEnabled, b.recoverRate = true, true, recoverRate
	b.setState(targetState, now, reason)
	return b.transition(key, from, now)
}

// Reset 恢复指定四维 bucket。方式与币种同时留空时清除该 MID 的全部统计。
func (cb *CircuitBreaker) Reset(bizType int64, channelCode string, accountID int64, dimensionsAndReason ...string) CircuitTransition {
	var method, currency, reason string
	switch len(dimensionsAndReason) {
	case 1:
		reason = dimensionsAndReason[0]
	case 3:
		method, currency, reason = dimensionsAndReason[0], dimensionsAndReason[1], dimensionsAndReason[2]
	default:
		return CircuitTransition{}
	}
	return cb.reset(bizType, channelCode, accountID, method, currency, reason, true)
}

func (cb *CircuitBreaker) reset(bizType int64, channelCode string, accountID int64, methodCode, currency, reason string, persist bool) CircuitTransition {
	key := makeCircuitKey(bizType, channelCode, accountID, methodCode, currency)
	if persist && key.methodCode == "" && key.currency == "" {
		_ = cb.SyncFromStore(context.Background())
	}
	cb.mu.Lock()
	defer cb.mu.Unlock()
	now := cb.nowFn().UTC()
	if strings.TrimSpace(reason) == "" {
		reason = "人工恢复熔断状态"
	}
	if key.methodCode != "" || key.currency != "" {
		if persist {
			cb.refreshSharedKey(key)
		}
		b := cb.getOrCreate(key)
		tr := b.close(key, now, reason)
		if persist {
			cb.persistState(key, b)
		}
		return tr
	}
	var result CircuitTransition
	for k, b := range cb.buckets {
		if k.bizType == key.bizType && k.accountID == key.accountID && k.channelCode == key.channelCode {
			tr := b.close(k, now, reason)
			if persist {
				cb.persistState(k, b)
			}
			if k.methodCode == "" && k.currency == "" {
				delete(cb.buckets, k)
			}
			if tr.Changed && (!result.Changed || tr.FromState == CircuitOpen) {
				result = tr
			}
		}
	}
	return result
}

// Snapshot 返回当前时刻有效的滑窗指标与预计冷却状态，不消耗探活名额。
func (cb *CircuitBreaker) Snapshot(bizType int64, channelCode string, accountID int64, dimensions ...string) CircuitStatusSnapshot {
	key := circuitKeyForDimensions(bizType, channelCode, accountID, dimensions)
	cb.mu.Lock()
	defer cb.mu.Unlock()
	_, b := cb.activeBucket(key, false)
	return buildCircuitSnapshot(key, b, cb.nowFn().UTC())
}

// ListSnapshots 返回本机与共享存储观测到的状态，兼容旧调用方的三项筛选。
func (cb *CircuitBreaker) ListSnapshots(bizType int64, channelCode, state string) []CircuitStatusSnapshot {
	_ = cb.SyncFromStore(context.Background())
	ch, state := normalizeCircuitDimension(channelCode), normalizeCircuitDimension(state)
	cb.mu.Lock()
	defer cb.mu.Unlock()
	now := cb.nowFn().UTC()
	out := make([]CircuitStatusSnapshot, 0, len(cb.buckets))
	for key, b := range cb.buckets {
		if bizType != 0 && key.bizType != bizType || ch != "" && key.channelCode != ch {
			continue
		}
		snap := buildCircuitSnapshot(key, b, now)
		if state == "" || string(snap.State) == state {
			out = append(out, snap)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case a.BizType != b.BizType:
			return a.BizType < b.BizType
		case a.ChannelCode != b.ChannelCode:
			return a.ChannelCode < b.ChannelCode
		case a.AccountID != b.AccountID:
			return a.AccountID < b.AccountID
		case a.MethodCode != b.MethodCode:
			return a.MethodCode < b.MethodCode
		default:
			return a.Currency < b.Currency
		}
	})
	return out
}

func buildCircuitSnapshot(key circuitKey, b *circuitBucket, now time.Time) CircuitStatusSnapshot {
	s := CircuitStatusSnapshot{
		BizType: key.bizType, ChannelCode: key.channelCode, AccountID: key.accountID, MethodCode: key.methodCode,
		Currency: key.currency, State: CircuitClosed, SuccessRate: decimal.NewFromInt(1), LastEvent: "持续健康运行",
	}
	if b == nil {
		return s
	}
	s.State, s.LastEvent, s.UpdatedAt = b.visibleState(now), b.lastEvent, b.updatedAt
	s.RuleCode, s.ActionType, s.DegradeWeight, s.Reason = b.ruleCode, b.actionType, b.degradeWeight, b.reason
	s.ConsecFails = b.consecFails
	s.SampleCount, s.SuccessCount, s.AvgLatencyMs, s.SuccessRate = computeWindowStats(b.windowSamples(now))
	if !b.openedAt.IsZero() {
		t := b.openedAt
		s.OpenedAt = &t
	}
	if !b.cooldownUntil.IsZero() {
		t := b.cooldownUntil
		s.CooldownUntil = &t
	}
	if s.State == CircuitOpen {
		if left := b.cooldownUntil.Sub(now); left > 0 {
			s.CooldownLeftSec = int64((left-1)/time.Second + 1)
		}
	} else if s.State == CircuitHalfOpen {
		s.HalfOpenDone, s.HalfOpenPassed, s.HalfOpenTotal = b.halfOpenDone, b.halfOpenPassed, b.halfOpenTarget
		if b.state == CircuitOpen {
			s.LastEvent, s.UpdatedAt = "冷却结束，等待半开探测", b.cooldownUntil
		}
	}
	s.CooldownRemainSec, s.HalfOpenTarget = s.CooldownLeftSec, b.halfOpenTarget
	return s
}

func (cb *CircuitBreaker) getOrCreate(key circuitKey) *circuitBucket {
	b := cb.buckets[key]
	if b == nil {
		b = &circuitBucket{state: CircuitClosed, lastEvent: "持续健康运行"}
		cb.buckets[key] = b
	}
	return b
}

func (b *circuitBucket) visibleState(now time.Time) CircuitState {
	if b.state == CircuitOpen && b.autoRecover && !now.Before(b.cooldownUntil) {
		return CircuitHalfOpen
	}
	return b.state
}

func (b *circuitBucket) setState(to CircuitState, now time.Time, reason string) {
	b.state, b.updatedAt, b.stateChangedAt, b.lastEvent, b.reason = to, now, now, reason, reason
	b.halfOpenIssued, b.halfOpenDone, b.halfOpenPassed = 0, 0, 0
	b.cooldownUntil = time.Time{}
	switch to {
	case CircuitOpen:
		b.openedAt = now
		b.cooldownUntil = now.Add(boundedCircuitDuration(b.cooldownSeconds))
	case CircuitClosed:
		b.samples, b.consecFails, b.openedAt = nil, 0, time.Time{}
	}
}

func (b *circuitBucket) close(k circuitKey, now time.Time, reason string) CircuitTransition {
	tr := b.transition(k, b.visibleState(now), now)
	tr.Changed, tr.ToState, tr.Reason = tr.FromState != CircuitClosed, CircuitClosed, reason
	b.setState(CircuitClosed, now, reason)
	return tr
}

func (b *circuitBucket) transition(k circuitKey, from CircuitState, now time.Time) CircuitTransition {
	total, _, latency, rate := computeWindowStats(b.windowSamples(now))
	return CircuitTransition{
		Changed: from != b.state, FromState: from, ToState: b.state, BizType: k.bizType,
		ChannelCode: k.channelCode, AccountID: k.accountID, MethodCode: k.methodCode, Currency: k.currency,
		RuleCode: b.ruleCode, ActionType: b.actionType, Reason: b.reason, NotifyEnabled: b.notifyEnabled,
		SuccessRate: rate, AvgLatencyMs: latency, ConsecFails: b.consecFails, SampleCount: total,
	}
}

func (b *circuitBucket) windowSamples(now time.Time) []circuitSample {
	sec := b.windowSeconds
	if sec <= 0 {
		sec = 300
	}
	cutoff := now.Add(-boundedCircuitDuration(sec))
	i := 0
	for i < len(b.samples) && b.samples[i].at.Before(cutoff) {
		i++
	}
	return b.samples[i:]
}

// activeBucket 优先使用命中的精确状态，依次回退到旧 MID 和通道级人工覆盖。
func (cb *CircuitBreaker) activeBucket(key circuitKey, refresh bool) (circuitKey, *circuitBucket) {
	keys := [3]circuitKey{key}
	count := 1
	if key.methodCode != "" || key.currency != "" {
		keys[count] = makeCircuitKey(key.bizType, key.channelCode, key.accountID, "", "")
		count++
	}
	if key.accountID != 0 && key.channelCode != "" {
		keys[count] = makeCircuitKey(key.bizType, key.channelCode, 0, "", "")
		count++
	}
	if refresh && cb.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		for _, k := range keys[:count] {
			cb.loadSharedKey(ctx, k)
			if b := cb.buckets[k]; b != nil && b.state != CircuitClosed {
				return k, b
			}
		}
	} else {
		for _, k := range keys[:count] {
			if b := cb.buckets[k]; b != nil && b.state != CircuitClosed {
				return k, b
			}
		}
	}
	return key, cb.buckets[key]
}

func circuitKeyForDimensions(bizType int64, channelCode string, accountID int64, dimensions []string) circuitKey {
	if len(dimensions) == 2 {
		return makeCircuitKey(bizType, channelCode, accountID, dimensions[0], dimensions[1])
	}
	return makeCircuitKey(bizType, channelCode, accountID, "", "")
}

func makeCircuitKey(bizType int64, channelCode string, accountID int64, methodCode, currency string) circuitKey {
	return circuitKey{bizType, normalizeCircuitDimension(channelCode), accountID,
		normalizeCircuitDimension(methodCode), normalizeCircuitDimension(currency)}
}

func normalizeCircuitDimension(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func boundedCircuitDuration(seconds int64) time.Duration {
	return time.Duration(min(seconds, (1<<63-1)/int64(time.Second))) * time.Second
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
