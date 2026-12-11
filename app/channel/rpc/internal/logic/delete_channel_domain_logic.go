package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// DeleteChannelDomainLogic 负责删除通道域名池记录并广播全集群淘汰域名与凭据 L1 缓存。
type DeleteChannelDomainLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeleteChannelDomainLogic 创建通道域名删除处理器。
func NewDeleteChannelDomainLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteChannelDomainLogic {
	return &DeleteChannelDomainLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteChannelDomain 按 id 或 domain_name 删除 t_channel_domain_pool 记录并写入审计日志。
func (l *DeleteChannelDomainLogic) DeleteChannelDomain(in *pb.DeleteChannelDomainReq) (*pb.DeleteChannelDomainResp, error) {
	if in.Id == 0 && strings.TrimSpace(in.DomainName) == "" {
		return nil, status.Error(codes.InvalidArgument, "id or domain_name is required")
	}
	var (
		existing *model.TChannelDomainPool
		err      error
	)
	if in.Id > 0 {
		existing, err = l.svcCtx.DomainPoolModel.FindOne(l.ctx, int64(in.Id))
	} else {
		existing, err = l.svcCtx.DomainPoolModel.FindOneByDomainName(l.ctx, strings.TrimSpace(in.DomainName))
	}
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.DeleteChannelDomainResp{Deleted: false}, nil
		}
		return nil, status.Errorf(codes.Internal, "query channel domain failed: %v", err)
	}

	beforeBytes, _ := json.Marshal(existing)
	if delErr := l.svcCtx.DomainPoolModel.Delete(l.ctx, existing.Id); delErr != nil {
		return nil, status.Errorf(codes.Internal, "delete channel domain failed: %v", delErr)
	}
	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateDomains(l.ctx, "delete_domain:"+existing.DomainName)
	}
	if l.svcCtx.AuditLogModel != nil {
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      existing.Id,
			ChannelCode:   "GLOBAL_DOMAIN_POOL",
			Action:        "DELETE",
			BeforeData:    nullString(string(beforeBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        strings.TrimSpace(in.Reason),
		})
	}
	return &pb.DeleteChannelDomainResp{Deleted: true}, nil
}
