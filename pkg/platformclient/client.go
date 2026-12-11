// Package platformclient 封装 trade_go 调用 platform_admin 内部接口的签名 HTTP 客户端，
// 涵盖操作审计上报、管理员简介批量查询（带本地 TTL 缓存）、权限清单同步及业务菜单同步四个标准契约。
package platformclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"trade_go/pkg/crypto"
	"trade_go/pkg/trace"
)

// 与 platform_admin 约定的内部接口签名请求头与固定路径。
const (
	HeaderCaller         = "X-Internal-Caller"      // 调用方业务域标识（如 acquiring）
	HeaderTimestamp      = "X-Internal-Timestamp"   // 请求时间戳（Unix 秒）
	HeaderKeyVersion     = "X-Internal-Key-Version" // 签名密钥版本
	HeaderIdempotencyKey = "X-Idempotency-Key"      // 幂等键（用于审计上报与权限同步防重）
	HeaderSignature      = "X-Internal-Signature"   // HMAC-SHA256 十六进制签名

	PathOperationAudits = "/internal/v1/operation-audits"     // 上报后台写操作审计日志
	PathBatchAccount    = "/internal/v1/accounts/batch-brief" // 批量查询管理员显示名
	PathPermissionsSync = "/internal/v1/permissions/sync"     // 幂等同步业务域权限码目录
	PathMenusSync       = "/internal/v1/menus/sync"           // 幂等同步业务域侧边栏菜单树
)

// Config 定义 platform_admin 内部客户端配置。
type Config struct {
	BaseURL    string        // 内部接口基地址（如 http://127.0.0.1:18088）
	Caller     string        // 调用方标识（如 "acquiring"）
	KeyVersion string        // 签名密钥版本（如 "v1"）
	SigningKey []byte        // 双方共享的 HMAC-SHA256 密钥
	Timeout    time.Duration // HTTP 请求超时时间（默认 3 秒）
	CacheTTL   time.Duration // 管理员简介本地缓存有效期（默认 5 分钟）
	HTTPClient *http.Client  // 可选自定义 HTTP 客户端（便于测试注入）
	NowFunc    func() time.Time
}

// OperationAuditRequest 对应 POST /internal/v1/operation-audits 请求体。
type OperationAuditRequest struct {
	AccountID       uint64 `json:"account_id"`                  // 操作管理员 ID
	BizDomain       string `json:"biz_domain"`                  // 业务域（默认取 Caller）
	ActionCode      string `json:"action_code"`                 // 动作编码（通常与权限码一致）
	Result          uint8  `json:"result"`                      // 操作结果（1:成功 2:失败）
	CustomerID      uint64 `json:"customer_id,omitempty"`       // 关联商户 ID
	ObjectID        uint64 `json:"object_id,omitempty"`         // 目标记录主键 ID
	TargetType      string `json:"target_type,omitempty"`       // 目标资源类型（如 merchant/payin_order）
	TargetDisplayID string `json:"target_display_id,omitempty"` // 便于展示的目标业务单号或编码
	BeforeJSON      any    `json:"before_json,omitempty"`       // 变更前快照
	AfterJSON       any    `json:"after_json,omitempty"`        // 变更后快照
	Reason          string `json:"reason,omitempty"`            // 操作原因或审批备注
	ErrorCode       string `json:"error_code,omitempty"`        // 失败时的错误码
	IP              string `json:"ip,omitempty"`                // 操作人客户端 IP
}

// AccountBrief 对应 POST /internal/v1/accounts/batch-brief 返回的管理员简介。
type AccountBrief struct {
	ID          string `json:"id"`           // 管理员 ID（字符串形式）
	LoginName   string `json:"login_name"`   // 登录名
	DisplayName string `json:"display_name"` // 展示名
	Status      uint8  `json:"status"`       // 账号状态
}

// PermissionItem 对应 POST /internal/v1/permissions/sync 的单条权限码定义。
type PermissionItem struct {
	Code   string `json:"code"`   // 权限码（如 acquiring.merchant.create）
	Name   string `json:"name"`   // 权限中文名称
	Module string `json:"module"` // 所属功能模块
}

// MenuNodeType 定义同步至 platform_admin 的菜单节点类型。
const (
	MenuNodeTypeGroup = "group" // 一级分组目录（不可点击跳转，仅聚合下级页面）
	MenuNodeTypePage  = "page"  // 可点击跳转的子应用页面（对应 iframe 路由路径）
)

// MenuItem 对应 POST /internal/v1/menus/sync 的单条业务菜单节点定义。
// 采用扁平数组 + ParentCode 表达树形层级，便于 platform_admin 按 (biz_domain, code) 幂等落库。
type MenuItem struct {
	Code        string   `json:"code"`                  // 菜单唯一编码（如 acquiring.menu.channels）
	ParentCode  string   `json:"parent_code,omitempty"` // 父级分组编码；顶级分组为空
	Name        string   `json:"name"`                  // 菜单中文展示名
	NodeType    string   `json:"node_type"`             // 节点类型：group 或 page
	Path        string   `json:"path,omitempty"`        // 页面路由路径（以 /acquiring/ 开头；group 为空）
	Icon        string   `json:"icon,omitempty"`        // 图标标识（Lucide 图标 kebab-case 名称）
	Permissions []string `json:"permissions,omitempty"` // 可见所需权限码（满足任一或超管即可见；空表示登录后可见）
	Sort        int      `json:"sort"`                  // 同级展示排序权重（升序）
	Visible     bool     `json:"visible"`               // 是否在侧边栏展示
}

type cachedBrief struct {
	brief     AccountBrief
	expiresAt time.Time
}

// Client 通过内网 HMAC 签名 HTTP JSON 与 platform_admin 通信。
type Client struct {
	baseURL    string
	caller     string
	keyVersion string
	signingKey []byte
	httpClient *http.Client
	cacheTTL   time.Duration
	nowFunc    func() time.Time

	cacheMu sync.RWMutex
	cache   map[uint64]cachedBrief
}

type operationAuditWire struct {
	BizDomain       string `json:"biz_domain"`
	AccountID       string `json:"account_id"`
	ActionCode      string `json:"action_code"`
	TargetType      string `json:"target_type,omitempty"`
	TargetDisplayID string `json:"target_display_id,omitempty"`
	ObjectID        string `json:"object_id,omitempty"`
	Result          uint8  `json:"result"`
	Reason          string `json:"reason,omitempty"`
	ErrorCode       string `json:"error_code,omitempty"`
	BeforeJSON      string `json:"before_json,omitempty"`
	AfterJSON       string `json:"after_json,omitempty"`
	IP              string `json:"ip,omitempty"`
}

// NewClient 创建 platform_admin 内部接口客户端实例。
func NewClient(cfg Config) *Client {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	cacheTTL := cfg.CacheTTL
	if cacheTTL <= 0 {
		cacheTTL = 5 * time.Minute
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: timeout}
	}
	nowFn := cfg.NowFunc
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	keyCopy := make([]byte, len(cfg.SigningKey))
	copy(keyCopy, cfg.SigningKey)

	return &Client{
		baseURL:    strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/"),
		caller:     strings.TrimSpace(cfg.Caller),
		keyVersion: strings.TrimSpace(cfg.KeyVersion),
		signingKey: keyCopy,
		httpClient: hc,
		cacheTTL:   cacheTTL,
		nowFunc:    nowFn,
		cache:      make(map[uint64]cachedBrief),
	}
}

// SignInternalPayload 按平台内网接口契约计算签名，最后一行为 X-Idempotency-Key（无值时为空行）。
func SignInternalPayload(key []byte, ts, caller, method, path string, body []byte, idempotencyKey ...string) string {
	idem := ""
	if len(idempotencyKey) > 0 {
		idem = strings.TrimSpace(idempotencyKey[0])
	}
	bodyHash := crypto.SHA256Hex(body)
	canonical := strings.Join([]string{ts, caller, method, path, bodyHash, idem}, "\n")
	return crypto.SignHMACSHA256(key, canonical)
}

func marshalOptionalJSONString(v any) (string, error) {
	if v == nil {
		return "", nil
	}
	if s, ok := v.(string); ok {
		return s, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ReportOperationAudit 向 platform_admin 幂等上报一条后台写操作审计日志。
func (c *Client) ReportOperationAudit(ctx context.Context, idempotencyKey string, req OperationAuditRequest) error {
	bizDomain := req.BizDomain
	if bizDomain == "" {
		bizDomain = c.caller
	}
	var objectID string
	if req.ObjectID > 0 {
		objectID = strconv.FormatUint(req.ObjectID, 10)
	}
	beforeJSON, err := marshalOptionalJSONString(req.BeforeJSON)
	if err != nil {
		return fmt.Errorf("platformclient: marshal before_json: %w", err)
	}
	afterJSON, err := marshalOptionalJSONString(req.AfterJSON)
	if err != nil {
		return fmt.Errorf("platformclient: marshal after_json: %w", err)
	}
	payload := operationAuditWire{
		BizDomain:       bizDomain,
		AccountID:       strconv.FormatUint(req.AccountID, 10),
		ActionCode:      req.ActionCode,
		TargetType:      req.TargetType,
		TargetDisplayID: req.TargetDisplayID,
		ObjectID:        objectID,
		Result:          req.Result,
		Reason:          req.Reason,
		ErrorCode:       req.ErrorCode,
		BeforeJSON:      beforeJSON,
		AfterJSON:       afterJSON,
		IP:              req.IP,
	}
	return c.postJSON(ctx, PathOperationAudits, idempotencyKey, payload, nil)
}

// BatchGetAccountBriefs 批量将管理员 ID 转换为显示名信息；
// 优先命中本地 TTL 缓存，未命中的 ID 按单批最多 200 个分片回源查询。
func (c *Client) BatchGetAccountBriefs(ctx context.Context, ids []uint64) (map[uint64]AccountBrief, error) {
	result := make(map[uint64]AccountBrief, len(ids))
	if len(ids) == 0 {
		return result, nil
	}

	now := c.nowFunc()
	missing := make([]uint64, 0, len(ids))
	seen := make(map[uint64]struct{}, len(ids))

	// 先读本地缓存并去重，过滤掉零值 ID
	c.cacheMu.RLock()
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if item, ok := c.cache[id]; ok && now.Before(item.expiresAt) {
			result[id] = item.brief
		} else {
			missing = append(missing, id)
		}
	}
	c.cacheMu.RUnlock()

	if len(missing) == 0 {
		return result, nil
	}

	// 按契约限制单次最多查询 200 个管理员 ID
	for start := 0; start < len(missing); start += 200 {
		end := start + 200
		if end > len(missing) {
			end = len(missing)
		}
		var resp struct {
			Items []AccountBrief `json:"items"`
		}
		idStrings := make([]string, 0, end-start)
		for _, id := range missing[start:end] {
			idStrings = append(idStrings, strconv.FormatUint(id, 10))
		}
		if err := c.postJSON(ctx, PathBatchAccount, "", map[string]any{"ids": idStrings}, &resp); err != nil {
			return result, err
		}
		expiresAt := c.nowFunc().Add(c.cacheTTL)
		c.cacheMu.Lock()
		for _, item := range resp.Items {
			parsedID, err := strconv.ParseUint(item.ID, 10, 64)
			if err != nil {
				continue
			}
			result[parsedID] = item
			c.cache[parsedID] = cachedBrief{brief: item, expiresAt: expiresAt}
		}
		c.cacheMu.Unlock()
	}

	return result, nil
}

// SyncPermissions 将当前业务域的完整权限码清单幂等同步至 platform_admin。
func (c *Client) SyncPermissions(ctx context.Context, idempotencyKey string, items []PermissionItem) error {
	return c.postJSON(ctx, PathPermissionsSync, idempotencyKey, map[string]any{
		"items": items,
	}, nil)
}

// SyncMenus 将当前业务域的完整菜单目录幂等同步至 platform_admin，
// 宿主侧按 (biz_domain, code) 全量对齐（新增/更新/清理下线菜单）并结合权限码过滤展示。
func (c *Client) SyncMenus(ctx context.Context, idempotencyKey string, items []MenuItem) error {
	return c.postJSON(ctx, PathMenusSync, idempotencyKey, map[string]any{
		"biz_domain": c.caller,
		"items":      items,
	}, nil)
}

// postJSON 封装签名、透传 TraceID、发送 POST JSON 请求与响应解码的通用逻辑。
func (c *Client) postJSON(ctx context.Context, path, idempotencyKey string, reqBody any, out any) error {
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("platformclient: marshal request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("platformclient: build request: %w", err)
	}

	ts := strconv.FormatInt(c.nowFunc().UTC().Unix(), 10)
	sig := SignInternalPayload(c.signingKey, ts, c.caller, http.MethodPost, path, raw, idempotencyKey)

	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set(HeaderCaller, c.caller)
	req.Header.Set(HeaderTimestamp, ts)
	req.Header.Set(HeaderKeyVersion, c.keyVersion)
	req.Header.Set(HeaderSignature, sig)
	if idempotencyKey != "" {
		req.Header.Set(HeaderIdempotencyKey, idempotencyKey)
	}
	if traceID := trace.FromContext(ctx); traceID != "" {
		req.Header.Set(trace.HeaderTraceID, traceID)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("platformclient: post %s: %w", path, err)
	}
	defer resp.Body.Close()

	// 限制响应体最大读取 1MB，防止异常大响应导致内存膨胀
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("platformclient: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("platformclient: post %s returned HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	if out != nil && len(respBytes) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return fmt.Errorf("platformclient: decode response: %w", err)
		}
	}
	return nil
}
