package adapter

import (
	"fmt"
	"sort"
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

// Register 注册一个渠道适配器；强制校验编码非空、与 Metadata().Code 一致且不可重复注册。
func (r *Registry) Register(a ChannelAdapter) error {
	if a == nil {
		return fmt.Errorf("adapter: nil adapter")
	}
	code := strings.ToLower(strings.TrimSpace(a.Code()))
	if code == "" {
		return fmt.Errorf("adapter: empty adapter code")
	}
	metaCode := strings.ToLower(strings.TrimSpace(a.Metadata().Code))
	if metaCode != "" && metaCode != code {
		return fmt.Errorf("adapter: code mismatch: Code()=%q metadata.Code=%q", code, metaCode)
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

// GetPreauth 查找已注册且具备预授权请款/撤销扩展能力的适配器。
func (r *Registry) GetPreauth(code string) (PreauthAdapter, bool) {
	a, ok := r.Get(code)
	if !ok {
		return nil, false
	}
	pa, ok := a.(PreauthAdapter)
	return pa, ok
}

// GetReconcile 查找已注册且具备自动对账扩展能力的适配器。
func (r *Registry) GetReconcile(code string) (ReconcileAdapter, bool) {
	a, ok := r.Get(code)
	if !ok {
		return nil, false
	}
	ra, ok := a.(ReconcileAdapter)
	return ra, ok
}

// GetQuote 查找已注册且具备实时汇率查询扩展能力的适配器。
func (r *Registry) GetQuote(code string) (QuoteAdapter, bool) {
	a, ok := r.Get(code)
	if !ok {
		return nil, false
	}
	qa, ok := a.(QuoteAdapter)
	return qa, ok
}

// ListMetadata 返回所有已注册通道适配器的元数据快照（按 Code 升序稳定排序）。
func (r *Registry) ListMetadata() []ChannelMetadata {
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := make([]ChannelMetadata, 0, len(r.adapters))
	for _, a := range r.adapters {
		meta := a.Metadata()
		if strings.TrimSpace(meta.Code) == "" {
			meta.Code = strings.ToLower(strings.TrimSpace(a.Code()))
		}
		list = append(list, meta)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].Code < list[j].Code
	})
	return list
}
