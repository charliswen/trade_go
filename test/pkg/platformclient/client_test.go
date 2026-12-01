package platformclient_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charliswen/trade_go/pkg/crypto"
	"github.com/charliswen/trade_go/pkg/platformclient"
)

// roundTripFunc 内存 HTTP 传输替身，用于在无网络沙箱/CI 环境下测试签名 HTTP 客户端。
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestPlatformClientSignedCallsAndCache 验证 platformclient 的内网 HMAC-SHA256 签名正确性、
// 审计上报幂等键透传以及管理员简介批量查询的本地 TTL 缓存命中行为。
func TestPlatformClientSignedCallsAndCache(t *testing.T) {
	secret := []byte("fedcba9876543210fedcba9876543210")
	var batchCalls atomic.Int32
	var auditCalls atomic.Int32

	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(r.Body)
			ts := r.Header.Get(platformclient.HeaderTimestamp)
			caller := r.Header.Get(platformclient.HeaderCaller)
			sig := r.Header.Get(platformclient.HeaderSignature)
			expected := platformclient.SignInternalPayload(secret, ts, caller, r.Method, r.URL.Path, body)
			if !crypto.VerifyHMACSHA256(secret, ts+"\n"+caller+"\n"+r.Method+"\n"+r.URL.Path+"\n"+crypto.SHA256Hex(body), sig) || sig != expected {
				return &http.Response{
					StatusCode: http.StatusUnauthorized,
					Body:       io.NopCloser(bytes.NewBufferString(`{"code":"UNAUTHENTICATED"}`)),
					Header:     make(http.Header),
				}, nil
			}

			switch r.URL.Path {
			case platformclient.PathOperationAudits:
				if r.Header.Get(platformclient.HeaderIdempotencyKey) == "" {
					return &http.Response{
						StatusCode: http.StatusBadRequest,
						Body:       io.NopCloser(bytes.NewBufferString(`{"code":"BAD_REQUEST"}`)),
						Header:     make(http.Header),
					}, nil
				}
				auditCalls.Add(1)
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(`{"ok":true}`)),
					Header:     make(http.Header),
				}, nil
			case platformclient.PathBatchAccount:
				batchCalls.Add(1)
				buf, _ := json.Marshal(map[string]any{
					"items": []platformclient.AccountBrief{
						{ID: "10001", LoginName: "alice", DisplayName: "Alice Chen", Status: 1},
					},
				})
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(buf)),
					Header:     http.Header{"Content-Type": []string{"application/json"}},
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(bytes.NewBufferString(`{}`)),
					Header:     make(http.Header),
				}, nil
			}
		}),
	}

	client := platformclient.NewClient(platformclient.Config{
		BaseURL:    "http://platform-admin-internal.local:18088",
		Caller:     "acquiring",
		KeyVersion: "v1",
		SigningKey: secret,
		CacheTTL:   5 * time.Minute,
		HTTPClient: httpClient,
	})

	if err := client.ReportOperationAudit(context.Background(), "idem-001", platformclient.OperationAuditRequest{
		AccountID:       10001,
		ActionCode:      "acquiring.finance.withdraw_approve",
		Result:          1,
		TargetType:      "withdraw_order",
		TargetDisplayID: "WD2612010001",
	}); err != nil {
		t.Fatalf("ReportOperationAudit failed: %v", err)
	}
	if auditCalls.Load() != 1 {
		t.Fatalf("expected 1 audit call, got %d", auditCalls.Load())
	}

	got1, err := client.BatchGetAccountBriefs(context.Background(), []uint64{10001})
	if err != nil || got1[10001].DisplayName != "Alice Chen" {
		t.Fatalf("first BatchGetAccountBriefs failed: %+v err=%v", got1, err)
	}
	got2, err := client.BatchGetAccountBriefs(context.Background(), []uint64{10001})
	if err != nil || got2[10001].LoginName != "alice" {
		t.Fatalf("cached BatchGetAccountBriefs failed: %+v err=%v", got2, err)
	}
	if batchCalls.Load() != 1 {
		t.Fatalf("expected cache hit (1 call), got %d", batchCalls.Load())
	}
}
