package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
)

// UpdateMerchantGroupLogic 负责编辑或启停商户分组定义。
type UpdateMerchantGroupLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpdateMerchantGroupLogic 创建商户分组更新逻辑处理器。
func NewUpdateMerchantGroupLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateMerchantGroupLogic {
	return &UpdateMerchantGroupLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdateMerchantGroup 编辑或启停指定商户分组，失效行缓存并回填当前关联商户数量。
func (l *UpdateMerchantGroupLogic) UpdateMerchantGroup(in *pb.UpdateMerchantGroupReq) (*pb.UpdateMerchantGroupResp, error) {
	groupName := strings.TrimSpace(in.GroupName)
	if in.Id == 0 || groupName == "" {
		return nil, status.Error(codes.InvalidArgument, "id and group_name are required")
	}
	if in.Status != 1 && in.Status != 2 {
		return nil, status.Error(codes.InvalidArgument, "status must be 1 (enabled) or 2 (disabled)")
	}

	current, err := l.svcCtx.GroupModel.FindOne(l.ctx, int64(in.Id))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "merchant group not found")
		}
		return nil, status.Errorf(codes.Internal, "query merchant group failed: %v", err)
	}

	if _, err := l.svcCtx.DB.ExecCtx(l.ctx,
		"UPDATE `t_merchant_group` SET `group_name` = ?, `status` = ?, `remark` = ? WHERE `id` = ?",
		groupName, in.Status, strings.TrimSpace(in.Remark), current.Id,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "update merchant group failed: %v", err)
	}

	if evictErr := l.svcCtx.GroupModel.EvictCache(l.ctx, current.Id, current.GroupCode); evictErr != nil {
		l.Errorf("evict merchant group cache failed: id=%d err=%v", current.Id, evictErr)
	}

	updated, err := l.svcCtx.GroupModel.FindOne(l.ctx, current.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload merchant group failed: %v", err)
	}
	var merchantCount int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &merchantCount,
		"SELECT COUNT(*) FROM `t_merchant_group_rel` WHERE `group_id` = ?", current.Id,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "count group members failed: %v", err)
	}
	return &pb.UpdateMerchantGroupResp{
		Group: toMerchantGroupInfo(updated, merchantCount),
	}, nil
}
