package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
)

// BindReferrerLogic 负责将商户与介绍人建立返佣关联关系（支持双合作模式）。
type BindReferrerLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewBindReferrerLogic 创建介绍人绑定逻辑处理器。
func NewBindReferrerLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BindReferrerLogic {
	return &BindReferrerLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// BindReferrer 校验商户不能自绑定为自身介绍人后，写入 t_merchant_referrer 生效记录。
// coop_mode: 1=按交易额千分比/阶梯返佣，2=按毛利/固定分成模式（默认）。
func (l *BindReferrerLogic) BindReferrer(in *pb.BindReferrerReq) (*pb.BindReferrerResp, error) {
	if in.MerchantId == 0 || in.ReferrerId == 0 || in.MerchantId == in.ReferrerId {
		return nil, status.Error(codes.InvalidArgument, "invalid merchant_id or referrer_id")
	}
	coopMode := in.CoopMode
	if coopMode != 1 && coopMode != 2 {
		coopMode = 2
	}

	res, err := l.svcCtx.ReferrerModel.Insert(l.ctx, &model.TMerchantReferrer{
		MerchantId: int64(in.MerchantId),
		ReferrerId: int64(in.ReferrerId),
		CoopMode:   int64(coopMode),
		Status:     1, // 1: 生效中
		DeletedTs:  0, // 0: 未软删
		Remark:     strings.TrimSpace(in.Remark),
		OperatorId: int64(in.OperatorId),
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "bind referrer failed: %v", err)
	}
	id, _ := res.LastInsertId()
	return &pb.BindReferrerResp{BindingId: uint64(id)}, nil
}
