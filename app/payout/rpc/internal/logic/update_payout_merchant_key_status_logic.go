package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payout/domain"
	"github.com/charliswen/trade_go/app/payout/model"
	"github.com/charliswen/trade_go/app/payout/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payout/rpc/pb"
)

// UpdatePayoutMerchantKeyStatusLogic 负责变更代付商户 API 密钥状态（生效 / 宽限期 / 停用）。
type UpdatePayoutMerchantKeyStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpdatePayoutMerchantKeyStatusLogic 创建代付密钥状态变更处理器。
func NewUpdatePayoutMerchantKeyStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdatePayoutMerchantKeyStatusLogic {
	return &UpdatePayoutMerchantKeyStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdatePayoutMerchantKeyStatus 支持按 id 或 key_no 定位密钥并执行状态机校验后更新（已停用密钥禁止复启用）。
func (l *UpdatePayoutMerchantKeyStatusLogic) UpdatePayoutMerchantKeyStatus(in *pb.UpdatePayoutMerchantKeyStatusReq) (*pb.UpdatePayoutMerchantKeyStatusResp, error) {
	keyNo := strings.TrimSpace(in.KeyNo)
	if in.Id == 0 && keyNo == "" {
		return nil, status.Error(codes.InvalidArgument, "id or key_no is required")
	}

	var (
		current *model.TPayoutMerchantKey
		err     error
	)
	if in.Id > 0 {
		current, err = l.svcCtx.MerchantKeyModel.FindOne(l.ctx, int64(in.Id))
	} else {
		current, err = l.svcCtx.MerchantKeyModel.FindOneByKeyNo(l.ctx, keyNo)
	}
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout merchant key not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout merchant key failed: %v", err)
	}

	if err := domain.ValidateKeyStatusTransition(int32(current.Status), in.TargetStatus); err != nil {
		if in.TargetStatus < domain.KeyStatusActive || in.TargetStatus > domain.KeyStatusDisabled {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}

	current.Status = int64(in.TargetStatus)
	current.UpdatedBy = int64(in.OperatorId)
	if err := l.svcCtx.MerchantKeyModel.Update(l.ctx, current); err != nil {
		return nil, status.Errorf(codes.Internal, "update payout merchant key status failed: %v", err)
	}
	_ = l.svcCtx.MerchantKeyModel.EvictCache(l.ctx, current.Id, current.KeyNo)

	updated, err := l.svcCtx.MerchantKeyModel.FindOne(l.ctx, current.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload payout merchant key failed: %v", err)
	}
	return &pb.UpdatePayoutMerchantKeyStatusResp{Key: toPayoutMerchantKeyInfo(updated)}, nil
}
