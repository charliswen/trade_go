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

	"trade_go/pkg/crypto"
	"trade_go/pkg/platformclient"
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
	var syncCalls atomic.Int32
	var menuSyncCalls atomic.Int32

	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(r.Body)
			ts := r.Header.Get(platformclient.HeaderTimestamp)
			caller := r.Header.Get(platformclient.HeaderCaller)
			sig := r.Header.Get(platformclient.HeaderSignature)
			idem := r.Header.Get(platformclient.HeaderIdempotencyKey)
			expected := platformclient.SignInternalPayload(secret, ts, caller, r.Method, r.URL.Path, body, idem)
			if !crypto.VerifyHMACSHA256(secret, ts+"\n"+caller+"\n"+r.Method+"\n"+r.URL.Path+"\n"+crypto.SHA256Hex(body)+"\n"+idem, sig) || sig != expected {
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
				var auditWire struct {
					BizDomain       string `json:"biz_domain"`
					AccountID       string `json:"account_id"`
					ActionCode      string `json:"action_code"`
					TargetType      string `json:"target_type"`
					TargetDisplayID string `json:"target_display_id"`
					ObjectID        string `json:"object_id"`
					Result          uint8  `json:"result"`
					Reason          string `json:"reason"`
					ErrorCode       string `json:"error_code"`
					BeforeJSON      string `json:"before_json"`
					AfterJSON       string `json:"after_json"`
					IP              string `json:"ip"`
				}
				dec := json.NewDecoder(bytes.NewReader(body))
				dec.DisallowUnknownFields()
				if err := dec.Decode(&auditWire); err != nil || auditWire.AccountID != "10001" {
					return &http.Response{
						StatusCode: http.StatusBadRequest,
						Body:       io.NopCloser(bytes.NewBufferString(`{"code":"INVALID_INPUT"}`)),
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
				var batchWire struct {
					IDs []string `json:"ids"`
				}
				dec := json.NewDecoder(bytes.NewReader(body))
				dec.DisallowUnknownFields()
				if err := dec.Decode(&batchWire); err != nil || len(batchWire.IDs) != 1 || batchWire.IDs[0] != "10001" {
					return &http.Response{
						StatusCode: http.StatusBadRequest,
						Body:       io.NopCloser(bytes.NewBufferString(`{"code":"INVALID_INPUT"}`)),
						Header:     make(http.Header),
					}, nil
				}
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
			case platformclient.PathPermissionsSync:
				var syncWire struct {
					Items        []platformclient.PermissionItem `json:"items"`
					PruneMissing bool                            `json:"prune_missing"`
				}
				dec := json.NewDecoder(bytes.NewReader(body))
				dec.DisallowUnknownFields()
				if err := dec.Decode(&syncWire); err != nil || len(syncWire.Items) != 1 || syncWire.Items[0].Code != "acquiring.merchant.view" {
					return &http.Response{
						StatusCode: http.StatusBadRequest,
						Body:       io.NopCloser(bytes.NewBufferString(`{"code":"INVALID_INPUT"}`)),
						Header:     make(http.Header),
					}, nil
				}
				syncCalls.Add(1)
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(`{"synced":1,"pruned":0}`)),
					Header:     make(http.Header),
				}, nil
			case platformclient.PathMenusSync:
				var menuWire struct {
					Groups []platformclient.MenuGroup `json:"groups"`
				}
				dec := json.NewDecoder(bytes.NewReader(body))
				dec.DisallowUnknownFields()
				if err := dec.Decode(&menuWire); err != nil || len(menuWire.Groups) != 1 || menuWire.Groups[0].ID != "acquiring.channel" || len(menuWire.Groups[0].Items) != 1 || menuWire.Groups[0].Items[0].Path != "/ext/acquiring/channels" || menuWire.Groups[0].Items[0].Src != "/acquiring/channels" {
					return &http.Response{
						StatusCode: http.StatusBadRequest,
						Body:       io.NopCloser(bytes.NewBufferString(`{"code":"INVALID_INPUT"}`)),
						Header:     make(http.Header),
					}, nil
				}
				menuSyncCalls.Add(1)
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(`{"synced_groups":1,"synced_items":1}`)),
					Header:     make(http.Header),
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
		CustomerID:      88,
		ActionCode:      "acquiring.finance.withdraw_approve",
		Result:          1,
		TargetType:      "withdraw_order",
		TargetDisplayID: "WD2612010001",
		BeforeJSON:      map[string]any{"status": 1},
	}); err != nil {
		t.Fatalf("ReportOperationAudit failed: %v", err)
	}
	if auditCalls.Load() != 1 {
		t.Fatalf("expected 1 audit call, got %d", auditCalls.Load())
	}

	if err := client.SyncPermissions(context.Background(), "perm-001", []platformclient.PermissionItem{
		{Code: "acquiring.merchant.view", Name: "查看商户", Module: "商户管理"},
	}); err != nil {
		t.Fatalf("SyncPermissions failed: %v", err)
	}
	if syncCalls.Load() != 1 {
		t.Fatalf("expected 1 sync call, got %d", syncCalls.Load())
	}

	menuRes, err := client.SyncMenus(context.Background(), "menu-001", []platformclient.MenuGroup{
		{
			ID:        "acquiring.channel",
			Label:     "渠道与路由",
			SortOrder: 50,
			Items: []platformclient.MenuItem{
				{Path: "/ext/acquiring/channels", Label: "通道列表", Src: "/acquiring/channels", Permissions: []string{"acquiring.channel.view"}},
			},
		},
	})
	if err != nil || menuRes.SyncedGroups != 1 || menuRes.SyncedItems != 1 {
		t.Fatalf("SyncMenus failed: res=%+v err=%v", menuRes, err)
	}
	if menuSyncCalls.Load() != 1 {
		t.Fatalf("expected 1 menu sync call, got %d", menuSyncCalls.Load())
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

// TestSyncBootstrapRetryAndClientErrorFastFail 验证 SyncBootstrap 在遇到 503 时按退避自动重试并最终成功，
// 而在遇到 403 命名空间越权等 4xx 错误时立即中止不重试。
func TestSyncBootstrapRetryAndClientErrorFastFail(t *testing.T) {
	secret := []byte("fedcba9876543210fedcba9876543210")

	// 场景 1：首次返回 503，二次返回 200
	var menuAttempts atomic.Int32
	retryClient := platformclient.NewClient(platformclient.Config{
		BaseURL:    "http://platform-admin-internal.local:18088",
		Caller:     "acquiring",
		KeyVersion: "v1",
		SigningKey: secret,
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == platformclient.PathMenusSync {
					if menuAttempts.Add(1) == 1 {
						return &http.Response{
							StatusCode: http.StatusServiceUnavailable,
							Body:       io.NopCloser(bytes.NewBufferString(`{"code":"DEPENDENCY_UNAVAILABLE"}`)),
							Header:     make(http.Header),
						}, nil
					}
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(bytes.NewBufferString(`{"synced_groups":1,"synced_items":1}`)),
						Header:     make(http.Header),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(`{"synced":1,"pruned":0}`)),
					Header:     make(http.Header),
				}, nil
			}),
		},
	})

	if err := retryClient.SyncBootstrap(context.Background(), platformclient.BootstrapSyncOptions{
		Permissions:    []platformclient.PermissionItem{{Code: "acquiring.channel.view", Name: "查看通道", Module: "渠道"}},
		Menus:          []platformclient.MenuGroup{{ID: "acquiring.channel", Label: "渠道", Items: []platformclient.MenuItem{{Path: "/ext/acquiring/channels", Label: "通道", Src: "/acquiring/channels"}}}},
		SyncMenus:      true,
		InitialBackoff: time.Millisecond,
		MaxBackoff:     5 * time.Millisecond,
	}); err != nil {
		t.Fatalf("SyncBootstrap expected retry success, got %v", err)
	}
	if menuAttempts.Load() != 2 {
		t.Fatalf("expected 2 menu attempts after 503 retry, got %d", menuAttempts.Load())
	}

	// 场景 2：403 客户端错误必须立即中止，禁止重试
	var forbiddenAttempts atomic.Int32
	failFastClient := platformclient.NewClient(platformclient.Config{
		BaseURL:    "http://platform-admin-internal.local:18088",
		Caller:     "acquiring",
		KeyVersion: "v1",
		SigningKey: secret,
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				forbiddenAttempts.Add(1)
				return &http.Response{
					StatusCode: http.StatusForbidden,
					Body:       io.NopCloser(bytes.NewBufferString(`{"code":"MENU_NAMESPACE_VIOLATION"}`)),
					Header:     make(http.Header),
				}, nil
			}),
		},
	})

	err := failFastClient.SyncBootstrap(context.Background(), platformclient.BootstrapSyncOptions{
		Menus:          []platformclient.MenuGroup{{ID: "bad.group", Label: "越权分组", Items: []platformclient.MenuItem{{Path: "/ext/bad", Label: "越权", Src: "/bad"}}}},
		SyncMenus:      true,
		InitialBackoff: time.Millisecond,
		MaxBackoff:     5 * time.Millisecond,
	})
	if err == nil || !platformclient.IsClientError(err) {
		t.Fatalf("expected client error, got %v", err)
	}
	if forbiddenAttempts.Load() != 1 {
		t.Fatalf("expected fast-fail without retry (1 attempt), got %d", forbiddenAttempts.Load())
	}
}
