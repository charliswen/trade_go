// Package validation 提供通道配置写入前的业务约束校验。
package validation

import (
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/router"
)

// ValidateWeightedTargets 校验加权分流策略下单条通道权重范围（1~100）及总和必须等于 100。
func ValidateWeightedTargets(strategy int64, targets []model.TRouteRuleTarget, label string) error {
	if strategy != router.RouteStrategyWeighted || len(targets) == 0 {
		return nil
	}
	var total int64
	for _, t := range targets {
		if t.Weight < 1 || t.Weight > 100 {
			return status.Errorf(codes.InvalidArgument, "%s 加权分流单条通道权重必须在 1~100 之间", label)
		}
		if t.Status == 1 {
			total += t.Weight
		}
	}
	if total != 100 {
		return status.Errorf(codes.InvalidArgument, "%s 加权分流所有候选通道权重之和必须等于 100（当前为 %d）", label, total)
	}
	return nil
}
