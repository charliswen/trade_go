package router

import (
	"context"
	"sync"
	"time"
)

// WeightedItem 描述参与平滑加权轮询（SWRR）的单个候选节点权重。
type WeightedItem struct {
	ProductID int64 // 候选通道产品 ID（作为状态映射主键，抗列表顺序抖动）
	Weight    int64 // 配置权重（<=0 时按 1 兜底）
}

// DispatchState 维护路由调度所需的并发安全状态：
// 1. 加权分流（SWRR）各候选产品的当前动态权重；
// 2. 顺序轮询（Round-Robin）的递增游标；
// 3. 可选接入 Redis DispatchCounterStore 实现多副本共享调度游标，无 Redis 时无缝回退进程内状态。
// 当 dryRun=true 时（路由模拟演练），仅读取状态快照而不修改线上真实计数器。
type DispatchState struct {
	mu    sync.Mutex
	swrr  map[string]map[int64]int64
	rr    map[string]uint64
	store DispatchCounterStore
}

// NewDispatchState 创建空的并发安全调度状态容器。
func NewDispatchState() *DispatchState {
	return &DispatchState{
		swrr: make(map[string]map[int64]int64),
		rr:   make(map[string]uint64),
	}
}

// SetCounterStore 注入分布式原子计数器存储（如 Redis INCR），使多副本顺序轮询与加权分流游标保持一致。
func (s *DispatchState) SetCounterStore(store DispatchCounterStore) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.store = store
	s.mu.Unlock()
}

// PickSWRR 使用平滑加权轮询算法（纯整数 int64 运算）从候选中选出本次首选索引：
// 若配置了分布式 DispatchCounterStore，则使用全局原子递增序号映射到按权重展开的确定性序列，保障多副本总体分流比例收敛；
// 未配置分布式存储时使用本机 Nginx SWRR 平滑加权算法。
func (s *DispatchState) PickSWRR(key string, items []WeightedItem, dryRun bool) int {
	if len(items) <= 1 {
		return 0
	}
	if s == nil {
		bestIdx := 0
		for i := 1; i < len(items); i++ {
			if items[i].Weight > items[bestIdx].Weight {
				bestIdx = i
			}
		}
		return bestIdx
	}

	s.mu.Lock()
	store := s.store
	s.mu.Unlock()

	if store != nil {
		var total uint64
		for _, it := range items {
			w := it.Weight
			if w <= 0 {
				w = 1
			}
			total += uint64(w)
		}
		if total > 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			var (
				seq uint64
				err error
			)
			if dryRun {
				seq, err = store.Get(ctx, "swrr:"+key)
			} else {
				seq, err = store.Incr(ctx, "swrr:"+key, 24*time.Hour)
			}
			cancel()
			if err == nil {
				slot := seq % total
				var acc uint64
				for i, it := range items {
					w := it.Weight
					if w <= 0 {
						w = 1
					}
					acc += uint64(w)
					if slot < acc {
						return i
					}
				}
			}
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	live := s.swrr[key]
	if live == nil {
		live = make(map[int64]int64, len(items))
		if !dryRun {
			s.swrr[key] = live
		}
	}

	var cur map[int64]int64
	if dryRun {
		cur = make(map[int64]int64, len(live))
		for k, v := range live {
			cur[k] = v
		}
	} else {
		cur = live
	}

	var total int64
	bestIdx := 0
	var bestCur int64
	for i, it := range items {
		w := it.Weight
		if w <= 0 {
			w = 1
		}
		total += w
		val := cur[it.ProductID] + w
		cur[it.ProductID] = val
		if i == 0 || val > bestCur {
			bestCur = val
			bestIdx = i
		}
	}
	cur[items[bestIdx].ProductID] -= total
	return bestIdx
}

// NextRoundRobin 返回顺序轮询的本次起始下标，并在 dryRun=false 时递增轮询游标（优先使用分布式 Redis 计数器）。
func (s *DispatchState) NextRoundRobin(key string, n int, dryRun bool) int {
	if n <= 1 || s == nil {
		return 0
	}
	s.mu.Lock()
	store := s.store
	s.mu.Unlock()

	if store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		var (
			seq uint64
			err error
		)
		if dryRun {
			seq, err = store.Get(ctx, "rr:"+key)
		} else {
			seq, err = store.Incr(ctx, "rr:"+key, 24*time.Hour)
		}
		cancel()
		if err == nil {
			return int(seq % uint64(n))
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	idx := int(s.rr[key] % uint64(n))
	if !dryRun {
		s.rr[key]++
	}
	return idx
}
