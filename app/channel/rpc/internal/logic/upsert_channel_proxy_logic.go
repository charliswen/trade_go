package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// UpsertChannelProxyLogic 负责新增或更新通道出口代理池节点，对可选认证凭据执行 AES-256-GCM 加密并广播全集群热更新。
type UpsertChannelProxyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertChannelProxyLogic 创建出口代理池写入处理器。
func NewUpsertChannelProxyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertChannelProxyLogic {
	return &UpsertChannelProxyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertChannelProxy 校验代理协议与端点合法性，加密认证信息写入 t_channel_proxy_pool 并联动刷新全集群账号缓存。
func (l *UpsertChannelProxyLogic) UpsertChannelProxy(in *pb.UpsertChannelProxyReq) (*pb.UpsertChannelProxyResp, error) {
	name := strings.TrimSpace(in.ProxyName)
	proxyType := strings.ToLower(strings.TrimSpace(in.ProxyType))
	endpoint := strings.TrimSpace(in.Endpoint)
	if name == "" || endpoint == "" {
		return nil, status.Error(codes.InvalidArgument, "proxy_name and endpoint are required")
	}
	if proxyType == "" {
		proxyType = "http"
	}
	if proxyType != "http" && proxyType != "https" && proxyType != "socks5" {
		return nil, status.Errorf(codes.InvalidArgument, "proxy_type must be http, https, or socks5, got %q", proxyType)
	}
	if _, _, err := net.SplitHostPort(endpoint); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "endpoint must be valid host:port, got %q", endpoint)
	}
	if egressIP := strings.TrimSpace(in.EgressIp); egressIP != "" && net.ParseIP(egressIP) == nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid egress_ip %q", egressIP)
	}
	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}

	existing, findErr := l.svcCtx.ProxyPoolModel.FindOneByProxyName(l.ctx, name)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query channel proxy %q failed: %v", name, findErr)
	}

	var authCipher sql.NullString
	if existing != nil && !in.ClearAuth {
		authCipher = existing.AuthCiphertext
	}
	if authPlain := strings.TrimSpace(in.AuthPlain); authPlain != "" {
		if l.svcCtx.AEAD == nil {
			return nil, status.Error(codes.FailedPrecondition, "credential AEAD not configured; cannot encrypt proxy auth")
		}
		enc, encErr := l.svcCtx.AEAD.Encrypt([]byte(authPlain))
		if encErr != nil {
			return nil, status.Errorf(codes.Internal, "encrypt proxy auth failed: %v", encErr)
		}
		authCipher = sql.NullString{String: enc, Valid: true}
	}

	row := &model.TChannelProxyPool{
		ProxyName:      name,
		ProxyType:      proxyType,
		Endpoint:       endpoint,
		AuthCiphertext: authCipher,
		EgressIp:       strings.TrimSpace(in.EgressIp),
		Status:         st,
		Remark:         strings.TrimSpace(in.Remark),
	}

	action := "CREATE"
	var beforeSnap string
	if existing == nil {
		res, err := l.svcCtx.ProxyPoolModel.Insert(l.ctx, row)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert channel proxy %q failed: %v", name, err)
		}
		if id, err := res.LastInsertId(); err == nil {
			row.Id = id
		}
	} else {
		action = "UPDATE"
		beforeSnap = marshalProxyAudit(existing)
		row.Id = existing.Id
		if err := l.svcCtx.ProxyPoolModel.Update(l.ctx, row); err != nil {
			return nil, status.Errorf(codes.Internal, "update channel proxy %q failed: %v", name, err)
		}
	}

	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateProxies(l.ctx, "upsert_proxy:"+name)
	}
	if l.svcCtx.AuditLogModel != nil {
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    5,
			TargetId:      row.Id,
			ChannelCode:   "GLOBAL_PROXY_POOL",
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(marshalProxyAudit(row)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        row.Remark,
		})
	}

	if reloaded, err := l.svcCtx.ProxyPoolModel.FindOneByProxyName(l.ctx, name); err == nil && reloaded != nil {
		row = reloaded
	}
	return &pb.UpsertChannelProxyResp{Proxy: buildChannelProxyInfo(row)}, nil
}

// marshalProxyAudit 输出脱敏后的代理池审计快照（不含 auth_ciphertext 凭据字段）。
func marshalProxyAudit(p *model.TChannelProxyPool) string {
	if p == nil {
		return ""
	}
	b, _ := json.Marshal(map[string]any{
		"id":         p.Id,
		"proxy_name": p.ProxyName,
		"proxy_type": p.ProxyType,
		"endpoint":   p.Endpoint,
		"has_auth":   p.AuthCiphertext.Valid && p.AuthCiphertext.String != "",
		"egress_ip":  p.EgressIp,
		"status":     p.Status,
		"remark":     p.Remark,
	})
	return string(b)
}
