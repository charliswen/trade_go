package httpx_test

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"trade_go/pkg/httpx"
)

// TestSSRFBlockedIPsAndURLs 验证非公网/云元数据/回环/私网 IP 与非 HTTPS 出站 URL 默认全部被阻断，仅公网 HTTPS 放行。
func TestSSRFBlockedIPsAndURLs(t *testing.T) {
	blockedIPs := []string{
		"127.0.0.1",
		"10.0.0.1",
		"172.16.0.5",
		"192.168.1.10",
		"169.254.169.254", // AWS / GCP / 阿里云元数据
		"100.64.0.1",      // CGNAT
		"0.0.0.0",
		"::1",
		"fe80::1",
		"fc00::1",
		"::ffff:127.0.0.1",
		"::ffff:169.254.169.254",
	}
	for _, raw := range blockedIPs {
		ip := netip.MustParseAddr(raw)
		if !httpx.IsForbiddenIP(ip) {
			t.Fatalf("expected ip %s to be forbidden", raw)
		}
	}

	allowedIPs := []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"}
	for _, raw := range allowedIPs {
		ip := netip.MustParseAddr(raw)
		if httpx.IsForbiddenIP(ip) {
			t.Fatalf("expected public ip %s to be allowed", raw)
		}
	}

	strict := httpx.OutboundURLOptionsForMode("pro", true)
	if strict.AllowHTTP || strict.AllowPrivateNetwork {
		t.Fatalf("pro mode must force AllowHTTP=false and AllowPrivateNetwork=false, got %+v", strict)
	}

	blockedURLs := []string{
		"http://merchant.example/cb",
		"https://169.254.169.254/latest/meta-data/",
		"https://127.0.0.1:18090/livez",
		"https://10.0.0.8/internal",
		"https://localhost/cb",
		"https://metadata.google.internal/computeMetadata/v1/",
		"https://user:pass@merchant.example/cb",
		"file:///etc/passwd",
	}
	for _, u := range blockedURLs {
		if err := httpx.ValidateOutboundURL(u, strict); err == nil {
			t.Fatalf("expected outbound url %q to be rejected under strict policy", u)
		}
	}

	if err := httpx.ValidateOutboundURL("https://merchant.example/webhook", strict); err != nil {
		t.Fatalf("expected valid public https url allowed, got %v", err)
	}

	// 验证 SafeDialContext 在建立 TCP 连接前即拦截直连私网/元数据 IP
	dialFn := httpx.SafeDialContext(nil, false)
	if _, err := dialFn(context.Background(), "tcp", "127.0.0.1:80"); !errors.Is(err, httpx.ErrOutboundHostBlocked) {
		t.Fatalf("expected SafeDialContext to block 127.0.0.1, got %v", err)
	}
	if _, err := dialFn(context.Background(), "tcp", "169.254.169.254:80"); !errors.Is(err, httpx.ErrOutboundHostBlocked) {
		t.Fatalf("expected SafeDialContext to block metadata ip, got %v", err)
	}
}
