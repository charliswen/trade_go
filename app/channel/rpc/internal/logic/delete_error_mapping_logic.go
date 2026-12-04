package logic

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// DeleteErrorMappingLogic 负责按 ID 删除上游错误码映射规则并广播缓存失效。
type DeleteErrorMappingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeleteErrorMappingLogic 创建错误码映射删除处理器。
func NewDeleteErrorMappingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteErrorMappingLogic {
	return &DeleteErrorMappingLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteErrorMapping 删除指定 ID 的 t_channel_error_mapping 记录并记录审计日志。
func (l *DeleteErrorMappingLogic) DeleteErrorMapping(in *pb.DeleteErrorMappingReq) (*pb.DeleteErrorMappingResp, error) {
	if in.Id == 0 {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}
	existing, err := l.svcCtx.ErrorMappingModel.FindOne(l.ctx, int64(in.Id))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.DeleteErrorMappingResp{Deleted: false}, nil
		}
		return nil, status.Errorf(codes.Internal, "query error mapping failed: %v", err)
	}
	if err := l.svcCtx.ErrorMappingModel.Delete(l.ctx, existing.Id); err != nil {
		return nil, status.Errorf(codes.Internal, "delete error mapping failed: %v", err)
	}
	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateErrorMappings(l.ctx, existing.ChannelCode, "delete_error_mapping")
	}
	if l.svcCtx.AuditLogModel != nil {
		beforeBytes, _ := json.Marshal(existing)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      existing.Id,
			ChannelCode:   existing.ChannelCode,
			Action:        "DELETE",
			BeforeData:    nullString(string(beforeBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
		})
	}
	return &pb.DeleteErrorMappingResp{Deleted: true}, nil
}
