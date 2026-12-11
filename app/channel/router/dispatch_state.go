package router

import "sync"

// WeightedItem 描述参与平滑加权轮询（SWRR）的单个候选节点权重。
type WeightedItem struct {
	ProductID int64 // 候选通道产品 ID（作为状态映射主键，抗列表顺序抖动）
	Weight    int64 // 配置权重（<=0 时按 1 兜底）
}

// DispatchState 维护路由调度所需的进程内并发安全状态：
// 1. 加权分流（SWRR）各候选产品的当前动态权重；
// 2. 顺序轮询（Round-Robin）的递增游标。
// 当 dryRun=true 时（路由模拟演练），仅读取状态快照而不修改线上真实计数器。
type DispatchState struct {
	mu   sync.Mutex
	swrr map[string]map[int64]int64
	rr   map[string]uint64
}

// NewDispatchState 创建空的并发安全调度状态容器。
func NewDispatchState() *DispatchState {
	return &DispatchState{
		swrr: make(map[string]map[int64]int64),
		rr:   make(map[string]uint64),
	}
}

// PickSWRR 使用 Nginx 平滑加权轮询算法（纯整数 int64 运算）从候选中选出本次首选索引：
// 每个候选累加其静态权重后挑选当前权重最高者作为首选，并将其当前权重减去总权重，从而保证分流比例精确且流量平滑。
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

// NextRoundRobin 返回顺序轮询的本次起始下标，并在 dryRun=false 时递增轮询游标。
func (s *DispatchState) NextRoundRobin(key string, n int, dryRun bool) int {
	if n <= 1 || s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := int(s.rr[key] % uint64(n))
	if !dryRun {
		s.rr[key]++
	}
	return idx
}
