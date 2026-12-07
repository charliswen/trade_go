package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/domain"
	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
)

// CheckMerchantNoLogic 负责校验商户号格式与唯一性。
type CheckMerchantNoLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCheckMerchantNoLogic 创建商户号查重逻辑处理器。
func NewCheckMerchantNoLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CheckMerchantNoLogic {
	return &CheckMerchantNoLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CheckMerchantNo 校验指定商户号格式并查询数据库确认是否可用。
func (l *CheckMerchantNoLogic) CheckMerchantNo(in *pb.CheckMerchantNoReq) (*pb.CheckMerchantNoResp, error) {
	no := strings.TrimSpace(in.MerchantNo)
	if no == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_no is required")
	}
	if err := domain.ValidateMerchantNo(no); err != nil {
		return &pb.CheckMerchantNoResp{
			Available: false,
			Reason:    err.Error(),
		}, nil
	}

	_, err := l.svcCtx.MerchantModel.FindOneByMerchantNo(l.ctx, no)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.CheckMerchantNoResp{Available: true}, nil
		}
		return nil, status.Errorf(codes.Internal, "query merchant_no failed: %v", err)
	}
	return &pb.CheckMerchantNoResp{
		Available: false,
		Reason:    "merchant_no already exists",
	}, nil
}
