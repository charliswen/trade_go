package handler

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/admin_api/svc"
	"trade_go/app/merchant/rpc/pb"
)

const (
	overviewTimeout     = 2 * time.Second
	overviewParallelism = 8
)

type merchantOverview struct {
	Total           int64                   `json:"total"`
	Items           []merchantOverviewItem  `json:"items"`
	Summary         merchantOverviewSummary `json:"summary"`
	DegradedSources []string                `json:"degraded_sources"`
}

type merchantOverviewItem struct {
	Merchant              overviewMerchantInfo `json:"merchant"`
	Balances              []overviewBalance    `json:"balances"`
	CurrencyCapabilities  []overviewCapability `json:"currency_capabilities"`
	PayinProductCount     int                  `json:"payin_product_count"`
	PayoutProductCount    int                  `json:"payout_product_count"`
	ExclusiveChannelCount int                  `json:"exclusive_channel_count"`
}

// overviewMerchantInfo 沿用列表的档案字段，并显式输出零值 KYB 状态及空数组。
type overviewMerchantInfo struct {
	*pb.MerchantInfo
	KybStatus           int32                        `json:"kyb_status"`
	Currencies          []string                     `json:"currencies"`
	Groups              []*pb.MerchantGroupBrief     `json:"groups"`
	CurrencyPermissions []overviewCurrencyPermission `json:"currency_permissions"`
}

type merchantOverviewSummary struct {
	TotalCount                int64  `json:"total_count"`
	MerchantCount             int64  `json:"merchant_count"`
	AgentCount                int64  `json:"agent_count"`
	ActiveCount               int64  `json:"active_count"`
	RiskCount                 int64  `json:"risk_count"`
	ObserveCount              int64  `json:"observe_count"`
	ThrottleCount             int64  `json:"throttle_count"`
	FrozenCount               int64  `json:"frozen_count"`
	KybPendingCount           int64  `json:"kyb_pending_count"`
	KybRejectedCount          int64  `json:"kyb_rejected_count"`
	FirstPendingKybMerchantID uint64 `json:"first_pending_kyb_merchant_id"`
	overviewUSDPool
}

// listMerchantsOverviewHandler 聚合商户列表，只有分页列表查询失败才返回错误。
func listMerchantsOverviewHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if svcCtx.MerchantRpc == nil {
			writeMerchantRPCError(w, r, "failed to list merchants", status.Error(codes.Unavailable, "merchant RPC unavailable"))
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()

		req := parseMerchantListQuery(r.URL.Query())
		req.ExcludeReferrer = req.MerchantType == 0
		sources := newOverviewSources(svcCtx)
		var tasks sync.WaitGroup
		var counts *pb.GetMerchantSummaryResp
		var usdPool overviewUSDPool
		tasks.Go(func() {
			summaryCtx, stop := context.WithTimeout(ctx, overviewTimeout)
			defer stop()
			counts, _ = fetchOverview(summaryCtx, sources, "merchant_summary", func() (*pb.GetMerchantSummaryResp, error) {
				return svcCtx.MerchantRpc.GetMerchantSummary(summaryCtx, &pb.GetMerchantSummaryReq{})
			})
		})
		tasks.Go(func() {
			usdCtx, stop := context.WithTimeout(ctx, overviewTimeout)
			defer stop()
			usdPool = sources.usdPool(usdCtx)
		})

		list, err := svcCtx.MerchantRpc.ListMerchants(ctx, req)
		if err != nil {
			cancel()
			writeMerchantRPCError(w, r, "failed to list merchants", err)
			return
		}
		pageCtx, stop := context.WithTimeout(ctx, overviewTimeout)
		defer stop()
		items := sources.pageItems(pageCtx, list.GetItems())
		tasks.Wait()

		writeJSON(w, http.StatusOK, merchantOverview{
			Total: list.GetTotal(),
			Items: items,
			Summary: merchantOverviewSummary{
				TotalCount: counts.GetTotalCount(), MerchantCount: counts.GetMerchantCount(), AgentCount: counts.GetAgentCount(),
				ActiveCount: counts.GetActiveCount(), RiskCount: counts.GetRiskCount(), ObserveCount: counts.GetObserveCount(),
				ThrottleCount: counts.GetThrottleCount(), FrozenCount: counts.GetFrozenCount(),
				KybPendingCount: counts.GetKybPendingCount(), KybRejectedCount: counts.GetKybRejectedCount(),
				FirstPendingKybMerchantID: counts.GetFirstPendingKybMerchantId(), overviewUSDPool: usdPool,
			},
			DegradedSources: sources.degradedSources(),
		})
	}
}

type overviewSources struct {
	svcCtx      *svc.ServiceContext
	slots       chan struct{}
	sourceSlots map[string]chan struct{}
	mu          sync.Mutex
	failed      map[string]struct{}
}

func newOverviewSources(svcCtx *svc.ServiceContext) *overviewSources {
	s := &overviewSources{
		svcCtx: svcCtx, slots: make(chan struct{}, overviewParallelism), failed: make(map[string]struct{}),
		sourceSlots: map[string]chan struct{}{
			"ledger": make(chan struct{}, 4), "payin": make(chan struct{}, 2),
			"payout": make(chan struct{}, 2), "channel": make(chan struct{}, 2),
		},
	}
	for name, available := range map[string]bool{
		"ledger": svcCtx.LedgerRpc != nil, "payin": svcCtx.PayinRpc != nil,
		"payout": svcCtx.PayoutRpc != nil, "channel": svcCtx.ChannelRpc != nil,
	} {
		if !available {
			s.failed[name] = struct{}{}
		}
	}
	return s
}

// markDegraded 每个请求对同一来源只记录一次失败，避免逐户刷屏。
func (s *overviewSources) markDegraded(ctx context.Context, name string, err error) {
	s.mu.Lock()
	_, exists := s.failed[name]
	s.failed[name] = struct{}{}
	s.mu.Unlock()
	if !exists {
		logx.WithContext(ctx).Errorf("merchant overview: %s degraded: %v", name, err)
	}
}

func (s *overviewSources) degradedSources() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, slices.Sorted(maps.Keys(s.failed))...)
}

// fetchOverview 限制可选 RPC 的总并发和单来源并发，避免单个慢服务耗尽全部并发额度。
func fetchOverview[T any](ctx context.Context, s *overviewSources, name string, call func() (T, error)) (result T, ok bool) {
	if slots := s.sourceSlots[name]; slots != nil {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		case <-ctx.Done():
			s.markDegraded(ctx, name, ctx.Err())
			return result, false
		}
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		s.markDegraded(ctx, name, ctx.Err())
		return result, false
	}
	if err := ctx.Err(); err != nil {
		s.markDegraded(ctx, name, err)
		return result, false
	}
	resp, err := call()
	if err != nil {
		s.markDegraded(ctx, name, err)
		return result, false
	}
	return resp, true
}

func (s *overviewSources) pageItems(ctx context.Context, merchants []*pb.MerchantInfo) []merchantOverviewItem {
	items := make([]merchantOverviewItem, len(merchants))
	// 页大小已由 RPC 限制。仅给下游调用加信号量，慢来源不会卡住后续商户的其他来源。
	var rows sync.WaitGroup
	for i, merchant := range merchants {
		rows.Go(func() { items[i] = s.item(ctx, merchant) })
	}
	rows.Wait()
	return items
}

func overviewForEach(n int, run func(int)) {
	jobs := make(chan int, n)
	for i := range n {
		jobs <- i
	}
	close(jobs)

	var workers sync.WaitGroup
	for range min(n, overviewParallelism) {
		workers.Go(func() {
			for i := range jobs {
				run(i)
			}
		})
	}
	workers.Wait()
}
