package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// GetPayoutMerchantPolicyLogic 查询商户代付业务策略配置。
type GetPayoutMerchantPolicyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetPayoutMerchantPolicyLogic 创建代付策略查询处理器。
func NewGetPayoutMerchantPolicyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPayoutMerchantPolicyLogic {
	return &GetPayoutMerchantPolicyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetPayoutMerchantPolicy 查询 t_payout_merchant_policy。
func (l *GetPayoutMerchantPolicyLogic) GetPayoutMerchantPolicy(in *pb.GetPayoutMerchantPolicyReq) (*pb.GetPayoutMerchantPolicyResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	row, err := l.svcCtx.MerchantPolicyModel.FindOneByMerchantIdAppIdCurrency(l.ctx, int64(in.MerchantId), int64(in.AppId), strings.ToUpper(strings.TrimSpace(in.Currency)))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.GetPayoutMerchantPolicyResp{}, nil
		}
		return nil, status.Errorf(codes.Internal, "query payout merchant policy: %v", err)
	}
	return &pb.GetPayoutMerchantPolicyResp{Item: policyToPB(row)}, nil
}
