package governor

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/pkg/hotcache"
)

// CacheScopeCircuitState 广播人工熔断切换，不同步各副本的流量样本。
const CacheScopeCircuitState = "circuit_state"

// CircuitStateCommand 携带人工状态与当次生效阈值，接收副本不再读库。
type CircuitStateCommand struct {
	BizType         int64           `json:"biz_type"`
	ChannelCode     string          `json:"channel_code"`
	AccountID       int64           `json:"channel_account_id"`
	MethodCode      string          `json:"method_code"`
	Currency        string          `json:"currency"`
	State           CircuitState    `json:"state"`
	CooldownSeconds int64           `json:"cooldown_seconds"`
	HalfOpenProbes  int64           `json:"half_open_probes"`
	RecoverRate     decimal.Decimal `json:"recover_rate"`
	Reason          string          `json:"reason"`
	Reset           bool            `json:"reset,omitempty"` // 旧接口可按整个 MID 清除。
}

// Apply 将人工操作应用到本机，不产生审计或二次广播。
func (cmd CircuitStateCommand) Apply(cb *CircuitBreaker) CircuitTransition {
	return cmd.apply(cb, true)
}

func (cmd CircuitStateCommand) apply(cb *CircuitBreaker, persist bool) CircuitTransition {
	if cmd.Reset {
		return cb.reset(cmd.BizType, cmd.ChannelCode, cmd.AccountID, cmd.MethodCode, cmd.Currency, cmd.Reason, persist)
	}
	return cb.setState(cmd.BizType, cmd.ChannelCode, cmd.AccountID, cmd.MethodCode, cmd.Currency,
		cmd.State, cmd.CooldownSeconds, cmd.HalfOpenProbes, cmd.RecoverRate, cmd.Reason, persist)
}

// BroadcastCircuitState 通知其他副本应用已在本机执行的人工状态切换。
func BroadcastCircuitState(ctx context.Context, manager *hotcache.Manager, cmd CircuitStateCommand) error {
	key, err := json.Marshal(cmd)
	if err != nil {
		return err
	}
	return manager.BroadcastChange(ctx, CacheScopeCircuitState, string(key), cmd.Reason)
}

// RegisterCircuitStateListener 应用其他副本发来的人工切换，不影响通用缓存失效。
func RegisterCircuitStateListener(manager *hotcache.Manager, breaker *CircuitBreaker) {
	manager.Register(CacheScopeCircuitState, circuitStateListener{breaker: breaker})
}

type circuitStateListener struct {
	breaker *CircuitBreaker
}

func (l circuitStateListener) DeleteLocal(key string) {
	var cmd CircuitStateCommand
	if err := json.Unmarshal([]byte(key), &cmd); err != nil {
		logx.Errorf("invalid circuit state command: %v", err)
		return
	}
	if cmd.BizType != 1 && cmd.BizType != 2 {
		return
	}
	// 共享存储可用时以最新记录为准，延迟到达的广播不能重新打开熔断。
	cb := l.breaker
	cb.mu.Lock()
	store := cb.store
	cb.mu.Unlock()
	_, dimensional := store.(DimensionalCircuitStateStore)
	if store != nil && (strings.TrimSpace(cmd.MethodCode) == "" || dimensional) {
		if err := cb.SyncFromStore(context.Background()); err == nil {
			return
		}
	}
	// 无共享存储或发生故障时，广播只更新本地状态，不回写。
	cmd.apply(cb, false)
}

// ClearLocal 忽略通用缓存失效，不清除正在保护交易的熔断状态。
func (l circuitStateListener) ClearLocal() {}
