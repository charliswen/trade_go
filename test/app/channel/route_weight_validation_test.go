package channel_test

import (
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/router"
	"trade_go/app/channel/validation"
)

// TestValidateWeightedTargets 验证加权分流策略下权重上下限及总和等于 100 的校验逻辑。
func TestValidateWeightedTargets(t *testing.T) {
	cases := []struct {
		name     string
		strategy int64
		targets  []model.TRouteRuleTarget
		wantErr  bool
	}{
		{
			name:     "valid_split_70_30",
			strategy: router.RouteStrategyWeighted,
			targets: []model.TRouteRuleTarget{
				{Weight: 70, Status: 1},
				{Weight: 30, Status: 1},
			},
			wantErr: false,
		},
		{
			name:     "valid_single_100",
			strategy: router.RouteStrategyWeighted,
			targets: []model.TRouteRuleTarget{
				{Weight: 100, Status: 1},
			},
			wantErr: false,
		},
		{
			name:     "reject_zero_weight",
			strategy: router.RouteStrategyWeighted,
			targets: []model.TRouteRuleTarget{
				{Weight: 0, Status: 1},
				{Weight: 100, Status: 1},
			},
			wantErr: true,
		},
		{
			name:     "reject_above_100_weight",
			strategy: router.RouteStrategyWeighted,
			targets: []model.TRouteRuleTarget{
				{Weight: 101, Status: 1},
			},
			wantErr: true,
		},
		{
			name:     "reject_sum_below_100",
			strategy: router.RouteStrategyWeighted,
			targets: []model.TRouteRuleTarget{
				{Weight: 70, Status: 1},
				{Weight: 20, Status: 1},
			},
			wantErr: true,
		},
		{
			name:     "reject_sum_above_100",
			strategy: router.RouteStrategyWeighted,
			targets: []model.TRouteRuleTarget{
				{Weight: 70, Status: 1},
				{Weight: 50, Status: 1},
			},
			wantErr: true,
		},
		{
			name:     "skip_priority_strategy",
			strategy: router.RouteStrategyPriority,
			targets: []model.TRouteRuleTarget{
				{Weight: 10, Status: 1},
				{Weight: 20, Status: 1},
			},
			wantErr: false,
		},
		{
			name:     "skip_round_robin_strategy",
			strategy: router.RouteStrategyRoundRobin,
			targets: []model.TRouteRuleTarget{
				{Weight: 150, Status: 1},
			},
			wantErr: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validation.ValidateWeightedTargets(tc.strategy, tc.targets, "TEST_RULE")
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				if status.Code(err) != codes.InvalidArgument {
					t.Fatalf("expected InvalidArgument, got %v", status.Code(err))
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
