package logic

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
)

// TestChannelProxyLogic 对出口代理池配置节点执行 TCP 连通性探活并测量往返延迟。
type TestChannelProxyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewTestChannelProxyLogic 创建出口代理连通性探活处理器。
func NewTestChannelProxyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *TestChannelProxyLogic {
	return &TestChannelProxyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// TestChannelProxy 按 id 或 proxy_name 查找代理节点，执行 TCP 握手探测并返回延迟与错误摘要。
func (l *TestChannelProxyLogic) TestChannelProxy(in *pb.TestChannelProxyReq) (*pb.TestChannelProxyResp, error) {
	if in.Id == 0 && strings.TrimSpace(in.ProxyName) == "" {
		return nil, status.Error(codes.InvalidArgument, "id or proxy_name is required")
	}
	var (
		row *model.TChannelProxyPool
		err error
	)
	if in.Id > 0 {
		row, err = l.svcCtx.ProxyPoolModel.FindOne(l.ctx, int64(in.Id))
	} else {
		row, err = l.svcCtx.ProxyPoolModel.FindOneByProxyName(l.ctx, strings.TrimSpace(in.ProxyName))
	}
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "channel proxy not found")
		}
		return nil, status.Errorf(codes.Internal, "query channel proxy failed: %v", err)
	}

	timeoutMs := int64(in.TimeoutMs)
	if timeoutMs <= 0 {
		timeoutMs = 5000
	}
	if timeoutMs > 15000 {
		timeoutMs = 15000
	}

	resp := &pb.TestChannelProxyResp{
		ProxyName: row.ProxyName,
		Endpoint:  row.Endpoint,
	}
	dialer := &net.Dialer{Timeout: time.Duration(timeoutMs) * time.Millisecond}
	start := time.Now()
	conn, dialErr := dialer.DialContext(l.ctx, "tcp", strings.TrimSpace(row.Endpoint))
	resp.LatencyMs = time.Since(start).Milliseconds()
	if dialErr != nil {
		resp.Reachable = false
		resp.ErrorMsg = dialErr.Error()
		return resp, nil
	}
	_ = conn.Close()
	resp.Reachable = true
	return resp, nil
}
