// Package health 提供面向 platform_admin 与 Kubernetes 的标准 /livez 存活探针与 /readyz 就绪探针。
package health

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// Checker 校验单个下游依赖（如 MySQL、Redis、下游 gRPC）是否就绪。
type Checker func(ctx context.Context) error

// Probe 封装服务的存活与依赖就绪检查逻辑。
type Probe struct {
	serviceName string
	startedAt   time.Time
	timeout     time.Duration

	mu       sync.RWMutex
	checkers map[string]Checker
}

// NewProbe 创建健康探针实例，timeout 未指定时默认 2 秒。
func NewProbe(serviceName string, timeout time.Duration) *Probe {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	return &Probe{
		serviceName: serviceName,
		startedAt:   time.Now().UTC(),
		timeout:     timeout,
		checkers:    make(map[string]Checker),
	}
}

// Register 注册一项依赖就绪检查函数。
func (p *Probe) Register(name string, fn Checker) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.checkers[name] = fn
}

// LivezHandler 处理 GET /livez 存活探测，仅反映进程存活与运行时长。
func (p *Probe) LivezHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": p.serviceName,
		"uptime":  time.Since(p.startedAt).Round(time.Second).String(),
	})
}

// ReadyzHandler 处理 GET /readyz 就绪探测，任一已注册依赖异常时返回 HTTP 503。
func (p *Probe) ReadyzHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), p.timeout)
	defer cancel()

	p.mu.RLock()
	snapshot := make(map[string]Checker, len(p.checkers))
	for k, v := range p.checkers {
		snapshot[k] = v
	}
	p.mu.RUnlock()

	checks := make(map[string]string, len(snapshot))
	ready := true
	for name, fn := range snapshot {
		if err := fn(ctx); err != nil {
			ready = false
			checks[name] = err.Error()
		} else {
			checks[name] = "ok"
		}
	}

	status := http.StatusOK
	overall := "ready"
	if !ready {
		status = http.StatusServiceUnavailable
		overall = "not_ready"
	}
	writeJSON(w, status, map[string]any{
		"status":  overall,
		"service": p.serviceName,
		"checks":  checks,
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
