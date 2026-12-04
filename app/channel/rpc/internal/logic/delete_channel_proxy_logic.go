package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// DeleteChannelProxyLogic 负责按代理名称删除出口代理池节点并广播全集群热更新。
type DeleteChannelProxyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeleteChannelProxyLogic 创建出口代理池删除处理器。
func NewDeleteChannelProxyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteChannelProxyLogic {
	return &DeleteChannelProxyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteChannelProxy 删除指定 proxy_name 的出口代理节点并写入审计日志。
func (l *DeleteChannelProxyLogic) DeleteChannelProxy(in *pb.DeleteChannelProxyReq) (*pb.DeleteChannelProxyResp, error) {
	name := strings.TrimSpace(in.ProxyName)
	if name == "" {
		return nil, status.Error(codes.InvalidArgument, "proxy_name is required")
	}
	existing, err := l.svcCtx.ProxyPoolModel.FindOneByProxyName(l.ctx, name)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &pb.DeleteChannelProxyResp{Deleted: false}, nil
		}
		return nil, status.Errorf(codes.Internal, "query channel proxy %q failed: %v", name, err)
	}
	if err := l.svcCtx.ProxyPoolModel.Delete(l.ctx, existing.Id); err != nil {
		return nil, status.Errorf(codes.Internal, "delete channel proxy %q failed: %v", name, err)
	}
	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateProxies(l.ctx, "delete_proxy:"+name)
	}
	if l.svcCtx.AuditLogModel != nil {
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      existing.Id,
			ChannelCode:   "GLOBAL_PROXY_POOL",
			Action:        "DELETE",
			BeforeData:    nullString(marshalProxyAudit(existing)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        strings.TrimSpace(in.Reason),
		})
	}
	return &pb.DeleteChannelProxyResp{Deleted: true}, nil
}
