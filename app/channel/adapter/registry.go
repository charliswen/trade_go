package adapter

import (
	"fmt"
	"strings"
	"sync"
)

// Registry 维护 channel 服务进程内已注册的全部上游 PSP 适配器（并发安全）。
type Registry struct {
	mu       sync.RWMutex
	adapters map[string]ChannelAdapter
}

// NewRegistry 创建空的适配器注册表。
func NewRegistry() *Registry {
	return &Registry{
		adapters: make(map[string]ChannelAdapter),
	}
}

// Register 注册一个渠道适配器；编码按小写归一化，禁止空编码或重复注册。
func (r *Registry) Register(a ChannelAdapter) error {
	code := strings.ToLower(strings.TrimSpace(a.Code()))
	if code == "" {
		return fmt.Errorf("adapter: empty adapter code")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.adapters[code]; exists {
		return fmt.Errorf("adapter: duplicate registration for %q", code)
	}
	r.adapters[code] = a
	return nil
}

// Get 根据适配器编码（大小写不敏感）查找已注册的渠道适配器。
func (r *Registry) Get(code string) (ChannelAdapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.adapters[strings.ToLower(strings.TrimSpace(code))]
	return a, ok
}
