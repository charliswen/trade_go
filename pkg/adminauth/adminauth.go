// Package adminauth 实现与 platform_admin 统一入口网关对接的签名验签与管理端权限鉴权中间件。
// trade_go 本地不保存管理员账号、角色与权限关系表，而是信任 platform_admin 网关签名注入的
// X-Admin-* 身份与权限头，并在路由层执行细粒度的 acquiring.* 权限码校验。
package adminauth

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charliswen/trade_go/pkg/crypto"
	"github.com/charliswen/trade_go/pkg/errx"
	"github.com/charliswen/trade_go/pkg/trace"
)

// platform_admin 统一入口网关反向代理时注入的可信身份与签名请求头。
const (
	HeaderBizDomain         = "X-Gateway-Biz-Domain"       // 业务域标识（收单侧为 acquiring）
	HeaderAccountID         = "X-Admin-Account-Id"         // 管理员账号 ID
	HeaderLoginName         = "X-Admin-Login-Name"         // 管理员登录名
	HeaderDisplayName       = "X-Admin-Display-Name"       // 管理员显示名（URL 编码）
	HeaderIsSuper           = "X-Admin-Is-Super"           // 是否超级管理员（true/false）
	HeaderPermissions       = "X-Admin-Permissions"        // 管理员在当前业务域的权限码列表（逗号分隔）
	HeaderPermissionsDigest = "X-Admin-Permissions-Digest" // X-Admin-Permissions 的 SHA-256 十六进制摘要
	HeaderClientIP          = "X-Client-IP"                // 真实客户端 IP
	HeaderTimestamp         = "X-Gateway-Timestamp"        // 网关签名 Unix 秒级时间戳
	HeaderKeyVersion        = "X-Gateway-Key-Version"      // 签名密钥版本（支持平滑轮换）
	HeaderSignature         = "X-Gateway-Signature"        // HMAC-SHA256 十六进制签名
)

// AdminContext 保存验签通过后的当前操作员身份与权限集合。
type AdminContext struct {
	BizDomain   string              // 业务域（如 acquiring）
	AccountID   uint64              // 管理员主键 ID（用于审计日志与操作人记录）
	LoginName   string              // 登录账号
	DisplayName string              // 显示名称
	IsSuper     bool                // 超级管理员标记（为 true 时放行所有权限校验）
	Permissions map[string]struct{} // 权限码集合
	ClientIP    string              // 终端来源 IP
	TraceID     string              // 全链路追踪 ID
}

// HasPermission 判断当前管理员是否拥有指定的单个权限码（超管默认返回 true）。
func (a *AdminContext) HasPermission(code string) bool {
	if a == nil {
		return false
	}
	if a.IsSuper {
		return true
	}
	_, ok := a.Permissions[code]
	return ok
}

// HasAnyPermission 判断当前管理员是否拥有给定权限码中的任意一个（超管默认返回 true）。
func (a *AdminContext) HasAnyPermission(codes ...string) bool {
	if a == nil {
		return false
	}
	if a.IsSuper {
		return true
	}
	for _, c := range codes {
		if _, ok := a.Permissions[c]; ok {
			return true
		}
	}
	return false
}

type ctxKey struct{}

// WithAdminContext 将验签后的 AdminContext 写入标准 context.Context。
func WithAdminContext(ctx context.Context, ac *AdminContext) context.Context {
	return context.WithValue(ctx, ctxKey{}, ac)
}

// FromContext 从 context.Context 中取出已验签的 AdminContext。
func FromContext(ctx context.Context) (*AdminContext, bool) {
	if ctx == nil {
		return nil, false
	}
	ac, ok := ctx.Value(ctxKey{}).(*AdminContext)
	return ac, ok && ac != nil
}

// Config 定义 platform_admin 网关验签器配置。
type Config struct {
	ExpectedBizDomain string            // 期望的业务域（如 "acquiring"），不匹配时直接拒绝
	SigningKeys       map[string][]byte // 密钥版本 -> 共享 HMAC 密钥（生产环境建议 >= 32 字节）
	MaxClockSkew      time.Duration     // 允许的最大时间戳偏差（默认 60 秒，防重放攻击）
	NowFunc           func() time.Time  // 可注入时间函数（便于单元测试）
}

// Verifier 校验由 platform_admin 统一入口网关转发的请求合法性。
type Verifier struct {
	expectedBizDomain string
	keys              map[string][]byte
	maxSkew           time.Duration
	nowFunc           func() time.Time
}

// NewVerifier 创建网关验签器实例，并对密钥切片做深拷贝以防外部篡改。
func NewVerifier(cfg Config) *Verifier {
	skew := cfg.MaxClockSkew
	if skew <= 0 {
		skew = 60 * time.Second
	}
	nowFn := cfg.NowFunc
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	keys := make(map[string][]byte, len(cfg.SigningKeys))
	for k, v := range cfg.SigningKeys {
		buf := make([]byte, len(v))
		copy(buf, v)
		keys[k] = buf
	}
	return &Verifier{
		expectedBizDomain: strings.TrimSpace(cfg.ExpectedBizDomain),
		keys:              keys,
		maxSkew:           skew,
		nowFunc:           nowFn,
	}
}

// BuildCanonical 按与 platform_admin（gatewayproxy.CanonicalString）约定的 10 行规范拼接待签名原文（换行符分隔）。
func BuildCanonical(ts, bizDomain, method, path, accountID, loginName, isSuper, permsDigest, clientIP, traceID string) string {
	return strings.Join([]string{
		ts,
		bizDomain,
		method,
		path,
		accountID,
		loginName,
		isSuper,
		permsDigest,
		clientIP,
		traceID,
	}, "\n")
}

// SignRequest 按 platform_admin 网关协议为 HTTP 请求注入身份头与 HMAC-SHA256 签名（主要用于单元测试与联调模拟）。
func SignRequest(r *http.Request, keyVersion string, key []byte, ac *AdminContext, now time.Time) {
	perms := make([]string, 0, len(ac.Permissions))
	for p := range ac.Permissions {
		perms = append(perms, p)
	}
	sort.Strings(perms)
	permsCSV := strings.Join(perms, ",")
	permsDigest := crypto.SHA256Hex([]byte(permsCSV))

	ts := strconv.FormatInt(now.UTC().Unix(), 10)
	accountIDStr := strconv.FormatUint(ac.AccountID, 10)
	isSuperStr := strconv.FormatBool(ac.IsSuper)

	canonical := BuildCanonical(ts, ac.BizDomain, r.Method, r.URL.Path, accountIDStr, ac.LoginName, isSuperStr, permsDigest, ac.ClientIP, ac.TraceID)
	sig := crypto.SignHMACSHA256(key, canonical)

	r.Header.Set(HeaderBizDomain, ac.BizDomain)
	r.Header.Set(HeaderAccountID, accountIDStr)
	r.Header.Set(HeaderLoginName, ac.LoginName)
	r.Header.Set(HeaderDisplayName, url.QueryEscape(ac.DisplayName))
	r.Header.Set(HeaderIsSuper, isSuperStr)
	r.Header.Set(HeaderPermissions, permsCSV)
	r.Header.Set(HeaderPermissionsDigest, permsDigest)
	r.Header.Set(HeaderClientIP, ac.ClientIP)
	if ac.TraceID != "" {
		r.Header.Set(trace.HeaderTraceID, ac.TraceID)
	}
	r.Header.Set(HeaderTimestamp, ts)
	r.Header.Set(HeaderKeyVersion, keyVersion)
	r.Header.Set(HeaderSignature, sig)
}

// Verify 对入站 HTTP 请求依次校验必填头、业务域、时间戳防重放、权限摘要完整性与 HMAC 签名，
// 全部通过后解析并返回 AdminContext。
func (v *Verifier) Verify(r *http.Request) (*AdminContext, error) {
	tsStr := strings.TrimSpace(r.Header.Get(HeaderTimestamp))
	keyVer := strings.TrimSpace(r.Header.Get(HeaderKeyVersion))
	sig := strings.TrimSpace(r.Header.Get(HeaderSignature))
	bizDomain := strings.TrimSpace(r.Header.Get(HeaderBizDomain))
	accountIDStr := strings.TrimSpace(r.Header.Get(HeaderAccountID))
	loginName := strings.TrimSpace(r.Header.Get(HeaderLoginName))
	isSuperStr := strings.TrimSpace(r.Header.Get(HeaderIsSuper))
	permsCSV := strings.TrimSpace(r.Header.Get(HeaderPermissions))
	permsDigest := strings.TrimSpace(r.Header.Get(HeaderPermissionsDigest))
	clientIP := strings.TrimSpace(r.Header.Get(HeaderClientIP))
	traceIDHeader := strings.TrimSpace(r.Header.Get(trace.HeaderTraceID))

	if tsStr == "" || keyVer == "" || sig == "" || accountIDStr == "" {
		return nil, errx.Unauthenticated("missing gateway authentication headers")
	}
	if v.expectedBizDomain != "" && bizDomain != v.expectedBizDomain {
		return nil, errx.Forbidden("mismatched gateway biz domain")
	}

	// 校验时间戳窗口，防止抓包重放攻击
	tsUnix, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return nil, errx.Unauthenticated("invalid gateway timestamp")
	}
	delta := v.nowFunc().UTC().Sub(time.Unix(tsUnix, 0).UTC())
	if delta < 0 {
		delta = -delta
	}
	if delta > v.maxSkew {
		return nil, errx.Unauthenticated("gateway signature timestamp expired")
	}

	key, ok := v.keys[keyVer]
	if !ok || len(key) == 0 {
		return nil, errx.Unauthenticated("unknown gateway signing key version")
	}

	// 在验证 HMAC 前先校验权限列表原文的 SHA-256 摘要，防止中间件篡改权限头
	computedDigest := crypto.SHA256Hex([]byte(permsCSV))
	if !strings.EqualFold(computedDigest, permsDigest) {
		return nil, errx.Unauthenticated("invalid permissions digest")
	}

	canonical := BuildCanonical(tsStr, bizDomain, r.Method, r.URL.Path, accountIDStr, loginName, isSuperStr, permsDigest, clientIP, traceIDHeader)
	if !crypto.VerifyHMACSHA256(key, canonical, sig) {
		return nil, errx.Unauthenticated("invalid gateway signature")
	}

	accountID, err := strconv.ParseUint(accountIDStr, 10, 64)
	if err != nil || accountID == 0 {
		return nil, errx.Unauthenticated("invalid admin account id")
	}
	isSuper, err := strconv.ParseBool(isSuperStr)
	if err != nil {
		return nil, errx.Unauthenticated("invalid is_super flag")
	}

	displayName := r.Header.Get(HeaderDisplayName)
	if unescaped, err := url.QueryUnescape(displayName); err == nil {
		displayName = unescaped
	}

	permSet := make(map[string]struct{})
	if permsCSV != "" {
		for _, p := range strings.Split(permsCSV, ",") {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				permSet[trimmed] = struct{}{}
			}
		}
	}

	return &AdminContext{
		BizDomain:   bizDomain,
		AccountID:   accountID,
		LoginName:   loginName,
		DisplayName: displayName,
		IsSuper:     isSuper,
		Permissions: permSet,
		ClientIP:    clientIP,
		TraceID:     trace.ExtractOrGenerate(r),
	}, nil
}

// Middleware 返回 HTTP 验签中间件：校验网关签名，并将 AdminContext 与 TraceID 注入请求上下文。
func (v *Verifier) Middleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, err := v.Verify(r)
		if err != nil {
			errx.WriteError(w, r, err)
			return
		}
		ctx := trace.WithTraceID(r.Context(), ac.TraceID)
		ctx = WithAdminContext(ctx, ac)
		w.Header().Set(trace.HeaderTraceID, ac.TraceID)
		next(w, r.WithContext(ctx))
	}
}

// RequirePermission 要求当前管理员持有指定的单个 acquiring.* 权限码，否则返回 403。
func RequirePermission(code string) func(http.HandlerFunc) http.HandlerFunc {
	return RequireAnyPermission(code)
}

// RequireAnyPermission 要求当前管理员为超管或至少持有 codes 中的任意一个权限码，否则返回 403。
func RequireAnyPermission(codes ...string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ac, ok := FromContext(r.Context())
			if !ok {
				errx.WriteError(w, r, errx.Unauthenticated("admin context missing"))
				return
			}
			if len(codes) == 0 || !ac.HasAnyPermission(codes...) {
				errx.WriteError(w, r, errx.Forbidden("permission denied: "+strings.Join(codes, "|")))
				return
			}
			next(w, r)
		}
	}
}
