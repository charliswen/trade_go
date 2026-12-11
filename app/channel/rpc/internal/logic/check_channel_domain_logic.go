package logic

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/httpx"
)

// CheckChannelDomainLogic 对域名池记录执行 DNS 解析、TLS 证书到期检查及 HTTPS 连通性探活（内置 SSRF 防护）。
type CheckChannelDomainLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCheckChannelDomainLogic 创建通道域名健康探活处理器。
func NewCheckChannelDomainLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CheckChannelDomainLogic {
	return &CheckChannelDomainLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CheckChannelDomain 执行 DNS 解析、SSL/TLS 证书有效期检测与 HTTPS HEAD 探活。
func (l *CheckChannelDomainLogic) CheckChannelDomain(in *pb.CheckChannelDomainReq) (*pb.CheckChannelDomainResp, error) {
	rawURL := strings.TrimSpace(in.DomainUrl)
	if rawURL == "" {
		var (
			row *model.TChannelDomainPool
			err error
		)
		if in.Id > 0 {
			row, err = l.svcCtx.DomainPoolModel.FindOne(l.ctx, int64(in.Id))
		} else if strings.TrimSpace(in.DomainName) != "" {
			row, err = l.svcCtx.DomainPoolModel.FindOneByDomainName(l.ctx, strings.TrimSpace(in.DomainName))
		} else {
			return nil, status.Error(codes.InvalidArgument, "id, domain_name, or domain_url is required")
		}
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				return nil, status.Error(codes.NotFound, "channel domain not found")
			}
			return nil, status.Errorf(codes.Internal, "load channel domain failed: %v", err)
		}
		rawURL = strings.TrimSpace(row.DomainUrl)
	}

	// SSRF 防护：严禁通过后台域名探活探测内网/环回/云元数据地址
	if ssrfErr := httpx.ValidateOutboundURL(rawURL, httpx.OutboundURLOptions{AllowHTTP: true, AllowPrivateNetwork: false}); ssrfErr != nil {
		return nil, status.Errorf(codes.InvalidArgument, "domain_url rejected by SSRF guard: %v", ssrfErr)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return nil, status.Errorf(codes.InvalidArgument, "invalid domain_url %q", rawURL)
	}

	resp := &pb.CheckChannelDomainResp{DomainUrl: rawURL}
	host := parsed.Hostname()
	port := parsed.Port()
	if port == "" {
		if strings.EqualFold(parsed.Scheme, "https") {
			port = "443"
		} else {
			port = "80"
		}
	}

	probeCtx, cancel := context.WithTimeout(l.ctx, 8*time.Second)
	defer cancel()

	// 1. DNS 解析
	ips, dnsErr := net.DefaultResolver.LookupIPAddr(probeCtx, host)
	if dnsErr != nil {
		resp.ErrorMsg = "dns lookup failed: " + dnsErr.Error()
		return resp, nil
	}
	for _, ip := range ips {
		resp.ResolvedIps = append(resp.ResolvedIps, ip.IP.String())
	}
	resp.DnsOk = len(resp.ResolvedIps) > 0

	// 2. TLS 证书检测（仅 HTTPS）
	if strings.EqualFold(parsed.Scheme, "https") {
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		tlsConn, tlsErr := tls.DialWithDialer(dialer, "tcp", net.JoinHostPort(host, port), &tls.Config{
			ServerName: host,
			MinVersion: tls.VersionTLS12,
		})
		if tlsErr != nil {
			resp.ErrorMsg = "tls handshake failed: " + tlsErr.Error()
		} else {
			state := tlsConn.ConnectionState()
			if len(state.PeerCertificates) > 0 {
				cert := state.PeerCertificates[0]
				resp.TlsOk = true
				resp.TlsIssuer = cert.Issuer.CommonName
				resp.TlsExpiresAt = cert.NotAfter.UTC().Format(time.RFC3339)
				resp.TlsDaysRemaining = int64(time.Until(cert.NotAfter).Hours() / 24)
			}
			_ = tlsConn.Close()
		}
	}

	// 3. HTTP/HTTPS 可达性探测
	start := time.Now()
	httpClient := &http.Client{
		Timeout: 6 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, reqErr := http.NewRequestWithContext(probeCtx, http.MethodHead, rawURL, nil)
	if reqErr != nil {
		resp.ErrorMsg = reqErr.Error()
		return resp, nil
	}
	httpResp, httpErr := httpClient.Do(req)
	resp.LatencyMs = time.Since(start).Milliseconds()
	if httpErr != nil {
		if resp.ErrorMsg == "" {
			resp.ErrorMsg = "http probe failed: " + httpErr.Error()
		}
		return resp, nil
	}
	_ = httpResp.Body.Close()
	resp.HttpStatus = int32(httpResp.StatusCode)
	resp.HttpsOk = httpResp.StatusCode > 0 && httpResp.StatusCode < 500
	return resp, nil
}
