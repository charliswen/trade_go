package router

import (
	"strings"

	"trade_go/app/channel/governor"
)

// AdmitCircuitCandidates 在基础能力、金额与策略裁决完成后才占用探测名额。
func AdmitCircuitCandidates(breaker *governor.CircuitBreaker, bizType int64, pool []ProductCandidate, candidates []SelectedCandidate, onTransition func(string, governor.CircuitTransition)) []SelectedCandidate {
	products := make(map[int64]ProductCandidate, len(pool))
	for _, p := range pool {
		products[p.ProductID] = p
	}
	type key struct {
		accountID        int64
		method, currency string
	}
	admitted := make(map[key]governor.CircuitDecision)
	out := candidates[:0]
	for _, candidate := range candidates {
		p := products[candidate.ProductID]
		if p.CircuitOpen {
			// 模板明确未启用熔断拦截时保留从预览阶段通过的候选。
			out = append(out, candidate)
			continue
		}
		k := key{p.AccountID, strings.ToUpper(strings.TrimSpace(p.MethodCode)), strings.ToUpper(strings.TrimSpace(p.Currency))}
		dec, ok := admitted[k]
		if !ok {
			dec = breaker.Evaluate(bizType, p.ChannelCode, p.AccountID, p.MethodCode, p.Currency)
			admitted[k] = dec
			if onTransition != nil && dec.Transition != nil {
				onTransition(p.AccountCode, *dec.Transition)
			}
		}
		if dec.Blocked || (ok && dec.ProbeLimited) {
			// 同一请求在全量熔断的同一半开维度下只返回一个产品档位。
			continue
		}
		out = append(out, candidate)
	}
	return out
}
