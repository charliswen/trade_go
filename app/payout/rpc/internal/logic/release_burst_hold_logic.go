package logic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// ReleaseBurstHoldLogic 解除商户因短时突发订单量触发的持续挂起状态（burst_hold_active 1 -> 0）。
type ReleaseBurstHoldLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewReleaseBurstHoldLogic 创建解除短时突发挂起处理器。
func NewReleaseBurstHoldLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReleaseBurstHoldLogic {
	return &ReleaseBurstHoldLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ReleaseBurstHold 按策略 ID 解除 burst_hold_active 挂起并记录解除时间与审计事件。
func (l *ReleaseBurstHoldLogic) ReleaseBurstHold(in *pb.ReleaseBurstHoldReq) (*pb.ReleaseBurstHoldResp, error) {
	if in.PolicyId == 0 {
		return nil, status.Error(codes.InvalidArgument, "policy_id is required")
	}
	policy, err := l.svcCtx.MerchantPolicyModel.FindOne(l.ctx, int64(in.PolicyId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout merchant policy not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout merchant policy: %v", err)
	}
	if in.MerchantId > 0 && uint64(policy.MerchantId) != in.MerchantId {
		return nil, status.Error(codes.PermissionDenied, "policy does not belong to merchant")
	}

	now := time.Now().UTC().Truncate(time.Second)
	policy.BurstHoldActive = 0
	policy.BurstReleasedAt = sql.NullTime{Time: now, Valid: true}
	if err := l.svcCtx.MerchantPolicyModel.Update(l.ctx, policy); err != nil {
		return nil, status.Errorf(codes.Internal, "release burst hold: %v", err)
	}

	writePayoutOutbox(l.ctx, l.svcCtx, "trade.payout.burst_hold_released", fmt.Sprintf("P%d", policy.Id), map[string]any{
		"policy_id":   policy.Id,
		"merchant_id": policy.MerchantId,
		"currency":    policy.Currency,
		"operator_id": in.OperatorId,
		"reason":      strings.TrimSpace(in.Reason),
		"released_at": now.Format(time.RFC3339),
	})

	pbPolicy := toPayoutMerchantPolicyInfo(policy)
	if allowed, aErr := l.svcCtx.MerchantPolicyModel.GetAllowEmptyMemberID(l.ctx, policy.Id); aErr == nil {
		pbPolicy.AllowEmptyMemberId = allowed
	}
	return &pb.ReleaseBurstHoldResp{Policy: pbPolicy}, nil
}
