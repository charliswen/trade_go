// Package platformclient 封装 trade_go 调用 platform_admin 内部接口的签名 HTTP 客户端，
// 涵盖操作审计上报、管理员简介批量查询（带本地 TTL 缓存）、权限清单同步及业务菜单同步四个标准契约。
package platformclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

// PermissionSyncResult 对应 POST /internal/v1/permissions/sync 的响应结果。
type PermissionSyncResult struct {
	Synced int `json:"synced"` // 本次同步写入或更新的权限数量
	Pruned int `json:"pruned"` // 开启 prune_missing 时清理的废弃权限数量
}

// MenuGroup 对应 POST /internal/v1/menus/sync 的单个业务导航分组（严格匹配 platform_admin 6.5 节契约）。
type MenuGroup struct {
	ID        string     `json:"id"`                   // 分组唯一标识（等于 caller 或以 <caller>. 开头）
	Label     string     `json:"label"`                // 分组展示名称（≤ 64 字符）
	SortOrder int        `json:"sort_order,omitempty"` // 排序权重（-10000 ~ 10000，越小越靠前）
	Items     []MenuItem `json:"items"`                // 分组下属菜单页面列表
}

// MenuItem 对应 POST /internal/v1/menus/sync 的单条业务导航菜单项。
type MenuItem struct {
	Path        string   `json:"path"`                  // 宿主侧路由（必须为 /ext/<caller> 或 /ext/<caller>/*）
	Label       string   `json:"label"`                 // 菜单项展示名称（≤ 64 字符）
	Src         string   `json:"src"`                   // 同源 iframe 加载路径（以单个 / 开头，如 /acquiring/channels）
	Permissions []string `json:"permissions,omitempty"` // 可见所需权限码（满足任一或超管即可见；留空表示已登录即可见）
}

// MenuSyncResult 对应 POST /internal/v1/menus/sync 的响应结果。
type MenuSyncResult struct {
	SyncedGroups int `json:"synced_groups"` // 本次同步的菜单分组数
	SyncedItems  int `json:"synced_items"`  // 本次同步的菜单项总数
}

// BootstrapSyncOptions 定义服务启动后台自动同步权限与菜单的参数。
type BootstrapSyncOptions struct {
	Permissions             []PermissionItem // 待同步权限码列表（为空则跳过权限同步）
	PruneMissingPermissions bool             // 是否清理当前业务域下未上报的废弃权限码
	Menus                   []MenuGroup      // 待同步导航菜单分组（SyncMenus 为 true 时上报）
	SyncMenus               bool             // 是否执行菜单同步（显式开关允许上报空数组清空菜单）
	InitialBackoff          time.Duration    // 失败重试初始退避时长（默认 1 秒）
	MaxBackoff              time.Duration    // 失败重试最大退避时长（默认 30 秒）
	RequestTimeout          time.Duration    // 单次同步请求超时（默认 10 秒）
	OnRetry                 func(step string, attempt int, err error, nextWait time.Duration)
}

// HTTPStatusError 表示 platform_admin 内网接口返回了非 2xx HTTP 状态码，
// 便于调用方区分 4xx 配置/命名空间错误（不重试）与 5xx 临时故障（退避重试）。
type HTTPStatusError struct {
	Path       string
	StatusCode int
	Body       string
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("platformclient: post %s returned HTTP %d: %s", e.Path, e.StatusCode, e.Body)
}

// IsClientError 判断错误是否为 4xx 客户端配置/参数/越权类错误。
func IsClientError(err error) bool {
	var statusErr *HTTPStatusError
	return errors.As(err, &statusErr) && statusErr.StatusCode >= 400 && statusErr.StatusCode < 500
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

// SyncPermissions 将当前业务域的完整权限码清单幂等同步至 platform_admin（不清理缺失权限）。
func (c *Client) SyncPermissions(ctx context.Context, idempotencyKey string, items []PermissionItem) error {
	_, err := c.SyncPermissionsWithOptions(ctx, idempotencyKey, items, false)
	return err
}

// SyncPermissionsWithOptions 将当前业务域的权限码清单幂等同步至 platform_admin，
// 当 pruneMissing 为 true 时，平台将在事务内自动清理本业务域下未上报的废弃权限及其授权。
func (c *Client) SyncPermissionsWithOptions(ctx context.Context, idempotencyKey string, items []PermissionItem, pruneMissing bool) (*PermissionSyncResult, error) {
	payload := map[string]any{
		"items": items,
	}
	if pruneMissing {
		payload["prune_missing"] = true
	}
	var res PermissionSyncResult
	if err := c.postJSON(ctx, PathPermissionsSync, idempotencyKey, payload, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// SyncMenus 将当前业务域的导航菜单分组幂等同步至 platform_admin（POST /internal/v1/menus/sync）。
// 传入空分组数组表示清空当前业务域在平台侧已注册的导航菜单。
func (c *Client) SyncMenus(ctx context.Context, idempotencyKey string, groups []MenuGroup) (*MenuSyncResult, error) {
	if groups == nil {
		groups = []MenuGroup{}
	}
	var res MenuSyncResult
	if err := c.postJSON(ctx, PathMenusSync, idempotencyKey, map[string]any{
		"groups": groups,
	}, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// SyncBootstrap 在服务启动阶段带指数退避自动同步权限与业务导航菜单：
// 遇到网络故障或 5xx 临时错误时持续退避重试，遇到 4xx 配置或命名空间越权错误时立即返回以便快速暴露。
func (c *Client) SyncBootstrap(ctx context.Context, opts BootstrapSyncOptions) error {
	initialBackoff := opts.InitialBackoff
	if initialBackoff <= 0 {
		initialBackoff = time.Second
	}
	maxBackoff := opts.MaxBackoff
	if maxBackoff < initialBackoff {
		maxBackoff = 30 * time.Second
	}
	reqTimeout := opts.RequestTimeout
	if reqTimeout <= 0 {
		reqTimeout = 10 * time.Second
	}

	retryLoop := func(step string, fn func(callCtx context.Context) error) error {
		backoff := initialBackoff
		for attempt := 1; ; attempt++ {
			callCtx, cancel := context.WithTimeout(ctx, reqTimeout)
			err := fn(callCtx)
			cancel()
			if err == nil {
				return nil
			}
			// 4xx 属于确定性契约/命名空间错误，严禁静默无限重试
			if IsClientError(err) || ctx.Err() != nil {
				return err
			}
			if opts.OnRetry != nil {
				opts.OnRetry(step, attempt, err, backoff)
			}
			timer := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
		}
	}

	if len(opts.Permissions) > 0 {
		if err := retryLoop("permissions", func(callCtx context.Context) error {
			_, err := c.SyncPermissionsWithOptions(callCtx, "", opts.Permissions, opts.PruneMissingPermissions)
			return err
		}); err != nil {
			return err
		}
	}
	if opts.SyncMenus {
		if err := retryLoop("menus", func(callCtx context.Context) error {
			_, err := c.SyncMenus(callCtx, "", opts.Menus)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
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
		return &HTTPStatusError{
			Path:       path,
			StatusCode: resp.StatusCode,
			Body:       strings.TrimSpace(string(respBytes)),
		}
	}
	if out != nil && len(respBytes) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return fmt.Errorf("platformclient: decode response: %w", err)
		}
	}
	return nil
}
