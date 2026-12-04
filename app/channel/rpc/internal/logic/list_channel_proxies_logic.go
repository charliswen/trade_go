package logic

import (
	"context"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// ListChannelProxiesLogic 负责查询统一托管的通道出口代理池列表（不返回明文认证密码）。
type ListChannelProxiesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListChannelProxiesLogic 创建通道出口代理池查询处理器。
func NewListChannelProxiesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChannelProxiesLogic {
	return &ListChannelProxiesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChannelProxies 按状态与协议类型筛选 t_channel_proxy_pool。
func (l *ListChannelProxiesLogic) ListChannelProxies(in *pb.ListChannelProxiesReq) (*pb.ListChannelProxiesResp, error) {
	where := make([]string, 0, 2)
	args := make([]any, 0, 2)
	if in.Status > 0 {
		where = append(where, "`status` = ?")
		args = append(args, in.Status)
	}
	if pt := strings.ToLower(strings.TrimSpace(in.ProxyType)); pt != "" {
		where = append(where, "`proxy_type` = ?")
		args = append(args, pt)
	}

	q := "SELECT `id`,`proxy_name`,`proxy_type`,`endpoint`,`auth_ciphertext`,`egress_ip`,`status`,`remark`,`created_at`,`updated_at` FROM `t_channel_proxy_pool`"
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY `id` ASC"

	var rows []model.TChannelProxyPool
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, q, args...); err != nil {
		return nil, status.Errorf(codes.Internal, "query channel proxies failed: %v", err)
	}

	items := make([]*pb.ChannelProxyInfo, 0, len(rows))
	for i := range rows {
		items = append(items, buildChannelProxyInfo(&rows[i]))
	}
	return &pb.ListChannelProxiesResp{Items: items}, nil
}

func buildChannelProxyInfo(r *model.TChannelProxyPool) *pb.ChannelProxyInfo {
	if r == nil {
		return nil
	}
	return &pb.ChannelProxyInfo{
		Id:        uint64(r.Id),
		ProxyName: r.ProxyName,
		ProxyType: r.ProxyType,
		Endpoint:  r.Endpoint,
		HasAuth:   r.AuthCiphertext.Valid && strings.TrimSpace(r.AuthCiphertext.String) != "",
		EgressIp:  r.EgressIp,
		Status:    int32(r.Status),
		Remark:    r.Remark,
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
	}
}
