package logic

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/model"
	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
)

// UnbindReferrerLogic 负责软解绑商户与介绍人的返佣关联关系（保留历史台账可追溯）。
type UnbindReferrerLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUnbindReferrerLogic 创建介绍人解绑逻辑处理器。
func NewUnbindReferrerLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UnbindReferrerLogic {
	return &UnbindReferrerLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UnbindReferrer 将指定的 t_merchant_referrer 绑定记录置为停用并写入 deleted_ts，允许后续重新绑定。
func (l *UnbindReferrerLogic) UnbindReferrer(in *pb.UnbindReferrerReq) (*pb.UnbindReferrerResp, error) {
	if in.BindingId == 0 {
		return nil, status.Error(codes.InvalidArgument, "binding_id is required")
	}

	row, err := l.svcCtx.ReferrerModel.FindOne(l.ctx, int64(in.BindingId))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "referrer binding not found")
		}
		return nil, status.Errorf(codes.Internal, "query referrer binding failed: %v", err)
	}
	if row.DeletedTs > 0 {
		return nil, status.Error(codes.NotFound, "referrer binding already unbound")
	}
	if in.MerchantId > 0 && row.MerchantId != int64(in.MerchantId) {
		return nil, status.Error(codes.InvalidArgument, "binding_id does not belong to merchant_id")
	}

	row.Status = 2
	row.DeletedTs = time.Now().UTC().Unix()
	if in.OperatorId > 0 {
		row.OperatorId = int64(in.OperatorId)
	}
	if reason := strings.TrimSpace(in.Reason); reason != "" {
		row.Remark = reason
	}

	if err := l.svcCtx.ReferrerModel.Update(l.ctx, row); err != nil {
		return nil, status.Errorf(codes.Internal, "unbind referrer failed: %v", err)
	}
	return &pb.UnbindReferrerResp{Ok: true}, nil
}
