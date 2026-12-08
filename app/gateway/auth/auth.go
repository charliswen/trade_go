// Package auth 提供商户 OpenAPI 网关（gateway）的代收/代付物理隔离鉴权中间件骨架：
//   - 安全隔离铁律：代收（ScopePayin）与代付（ScopePayout）各自独立加载专属公钥/密钥与 API IP 白名单，严禁混用；
//   - 统一校验链路：可信来源 IP 提取 -> 时间戳防重放窗 -> Nonce 防重放 -> 商户准入开关 -> IP 白名单 -> RSA2 / HMAC-SHA256 验签；
//   - 校验通过后将可信 AuthContext（含 MerchantID / AppID / GroupIDs / AgentChain）注入 context，下游强制覆盖请求体防越权。
package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"trade_go/pkg/crypto"
	"trade_go/pkg/errx"
	"trade_go/pkg/payutil"
)

// OpenAPI 标准鉴权请求头常量。
const (
	HeaderMerchantNo = "X-Merchant-No"
	HeaderAppID      = "X-App-Id"
	HeaderTimestamp  = "X-Timestamp"
	HeaderNonce      = "X-Nonce"
	HeaderSignature  = "X-Signature"
)

// BizScope 区分代收与代付两套相互隔离的 OpenAPI 鉴权域。
type BizScope int32

const (
	ScopePayin  BizScope = 1 // 代收 OpenAPI（独立对应 t_payin_merchant_key / t_payin_merchant_ip）
	ScopePayout BizScope = 2 // 代付 OpenAPI（独立对应 t_payout_merchant_key / t_payout_merchant_ip）
)

// 支持的 OpenAPI 签名算法标识（与 t_payin_merchant_key.sign_alg / t_payout_merchant_key.sign_alg 对齐）。
const (
	SignAlgRSA2       = "RSA2"
	SignAlgHMACSHA256 = "HMAC-SHA256"
)

// AuthKeyMaterial 封装单把已解密/可验签的商户密钥材料（支持轮换宽限期多把密钥并行验签）。
type AuthKeyMaterial struct {
	KeyNo        string
	SignAlg      string // RSA2 或 HMAC-SHA256
	PublicKeyPEM string // RSA2 商户公钥 PEM
	HMACSecret   string // HMAC-SHA256 解密后的对称密钥
}

// MerchantAPIAuth 封装按业务域（代收或代付）加载后的商户准入状态、验签密钥、白名单与路由继承上下文。
type MerchantAPIAuth struct {
	MerchantID   uint64
	MerchantNo   string
	AppID        uint64
	Allowed      bool
	DenyReason   string
	IPWhitelist  string            // 该业务域专属 API IP/CIDR 白名单（为空不限制）
	SignAlg      string            // RSA2 或 HMAC-SHA256（单密钥兼容字段）
	PublicKeyPEM string            // RSA2 商户公钥 PEM（单密钥兼容字段）
	HMACSecret   string            // HMAC-SHA256 解密后的对称密钥（单密钥兼容字段）
	Keys         []AuthKeyMaterial // 生效及宽限期密钥集合（非空时优先按列表逐一验签）
	GroupIDs     []uint64          // 商户所属启用分组 ID（透传给下游路由）
	AgentChain   []uint64          // 上级代理链（由近及远，透传给下游路由）
}

// CredentialProvider 由业务服务实现，严格按 BizScope 隔离加载代收或代付商户凭证与白名单。
type CredentialProvider interface {
	LoadMerchantAPIAuth(ctx context.Context, scope BizScope, merchantNo string, appID uint64) (*MerchantAPIAuth, error)
}

// NonceStore 抽象防重放 Nonce 存储（单测可用 MemoryNonceStore，生产环境可接入 pkg/redisx.TryAcquireOnce）。
type NonceStore interface {
	TryAcquire(ctx context.Context, key string, ttl time.Duration) (bool, error)
}

// AuthContext 保存已通过网关鉴权的可信商户身份上下文。
type AuthContext struct {
	MerchantID uint64
	MerchantNo string
	AppID      uint64
	Scope      BizScope
	ClientIP   string
	GroupIDs   []uint64
	AgentChain []uint64
}

type ctxKey struct{}

// FromContext 从请求上下文提取已鉴权的商户身份；未启用或未通过鉴权时返回 (nil, false)。
func FromContext(ctx context.Context) (*AuthContext, bool) {
	v, ok := ctx.Value(ctxKey{}).(*AuthContext)
	return v, ok && v != nil
}

// WithContext 将可信商户上下文写入 context（供测试与中间件使用）。
func WithContext(ctx context.Context, ac *AuthContext) context.Context {
	return context.WithValue(ctx, ctxKey{}, ac)
}

// Options 配置 OpenAPI 鉴权中间件的防重放时间窗、请求体上限、限流器与 Nonce 存储。
type Options struct {
	Enabled      bool          // false 时退化为仅提取可信 ClientIP 的透传模式（仅限本地无密钥联调）
	MaxClockSkew time.Duration // 允许客户端与服务端最大时钟偏差（默认 5 分钟）
	MaxBodyBytes int64         // 单次请求体最大读取字节数（默认 1MB）
	NonceStore   NonceStore    // 可选防重放 Nonce 存储（为 nil 时自动使用进程内 MemoryNonceStore）
	RateLimiter  RateLimiter   // 可选按商户隔离的入口令牌桶限流器（防单商户突发打垮下游 RPC）
	NowFunc      func() time.Time
}

// BuildCanonicalString 构造与 JSON 字段顺序无关的标准化待签名串：
// METHOD\nPATH\nRAW_QUERY\nTIMESTAMP\nNONCE\nSHA256_HEX(BODY)
func BuildCanonicalString(method, path, rawQuery, timestamp, nonce string, body []byte) string {
	sum := sha256.Sum256(body)
	return strings.Join([]string{
		strings.ToUpper(strings.TrimSpace(method)),
		path,
		rawQuery,
		strings.TrimSpace(timestamp),
		strings.TrimSpace(nonce),
		hex.EncodeToString(sum[:]),
	}, "\n")
}

// SignHMAC 使用 HMAC-SHA256 为标准待签名串生成十六进制签名（供商户 SDK 与单元测试复用）。
func SignHMAC(secret, canonical string) string {
	return crypto.SignHMACSHA256([]byte(secret), canonical)
}

// SignRSA2 使用商户 RSA 私钥为标准待签名串生成 SHA256WithRSA Base64 签名。
func SignRSA2(privateKeyPEM, canonical string) (string, error) {
	return crypto.SignSHA256WithRSA(privateKeyPEM, []byte(canonical))
}

// NewMiddleware 构造绑定到指定业务域（ScopePayin 或 ScopePayout）的独立鉴权中间件。
func NewMiddleware(scope BizScope, provider CredentialProvider, opts Options) func(http.HandlerFunc) http.HandlerFunc {
	if opts.MaxClockSkew <= 0 {
		opts.MaxClockSkew = 5 * time.Minute
	}
	if opts.MaxBodyBytes <= 0 {
		opts.MaxBodyBytes = 1 << 20
	}
	nowFn := opts.NowFunc
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	nonceStore := opts.NonceStore
	if nonceStore == nil {
		nonceStore = NewMemoryNonceStore()
	}

	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			clientIP := payutil.ExtractTrustedClientIP(r)
			if !opts.Enabled {
				// 未开启强验签时仍注入可信 ClientIP，便于本地联调
				ctx := WithContext(r.Context(), &AuthContext{
					Scope:    scope,
					ClientIP: clientIP,
				})
				next(w, r.WithContext(ctx))
				return
			}
			if provider == nil {
				errx.WriteError(w, r, errx.Internal("gateway auth provider not configured", errors.New("nil provider")))
				return
			}

			merchantNo := strings.TrimSpace(r.Header.Get(HeaderMerchantNo))
			tsStr := strings.TrimSpace(r.Header.Get(HeaderTimestamp))
			nonce := strings.TrimSpace(r.Header.Get(HeaderNonce))
			sig := strings.TrimSpace(r.Header.Get(HeaderSignature))
			if merchantNo == "" || tsStr == "" || nonce == "" || sig == "" {
				errx.WriteError(w, r, errx.Unauthenticated("missing required OpenAPI auth headers"))
				return
			}
			// 0. 按商户隔离的边缘限流保护（早于下游 RPC 调用，防止单商户突发放大下游压力）
			if opts.RateLimiter != nil && !opts.RateLimiter.Allow(scope, merchantNo) {
				errx.WriteError(w, r, errx.RateLimited("merchant request rate limit exceeded"))
				return
			}

			var appID uint64
			if appStr := strings.TrimSpace(r.Header.Get(HeaderAppID)); appStr != "" {
				parsedApp, err := strconv.ParseUint(appStr, 10, 64)
				if err != nil {
					errx.WriteError(w, r, errx.BadRequest("invalid X-App-Id header"))
					return
				}
				appID = parsedApp
			}

			// 1. 校验时间戳防重放时间窗
			tsSec, err := strconv.ParseInt(tsStr, 10, 64)
			if err != nil {
				errx.WriteError(w, r, errx.Unauthenticated("invalid X-Timestamp header"))
				return
			}
			reqTime := time.Unix(tsSec, 0).UTC()
			diff := nowFn().Sub(reqTime)
			if diff < 0 {
				diff = -diff
			}
			if diff > opts.MaxClockSkew {
				errx.WriteError(w, r, errx.Unauthenticated("request timestamp outside allowed window"))
				return
			}

			// 2. 读取并回填 Body 以便参与签名摘要校验且不破坏下游解码
			var bodyBytes []byte
			if r.Body != nil {
				limited := io.LimitReader(r.Body, opts.MaxBodyBytes+1)
				raw, readErr := io.ReadAll(limited)
				_ = r.Body.Close()
				if readErr != nil {
					errx.WriteError(w, r, errx.BadRequest("failed to read request body"))
					return
				}
				if int64(len(raw)) > opts.MaxBodyBytes {
					errx.WriteError(w, r, errx.BadRequest("request body exceeds limit"))
					return
				}
				bodyBytes = raw
				r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			}

			// 3. 按隔离业务域（Payin 或 Payout）加载商户准入状态、IP 白名单与验签凭证
			cred, err := provider.LoadMerchantAPIAuth(r.Context(), scope, merchantNo, appID)
			if err != nil {
				errx.WriteError(w, r, errx.Internal("failed to load merchant API auth", err))
				return
			}
			if cred == nil || !cred.Allowed {
				reason := "merchant access denied"
				if cred != nil && cred.DenyReason != "" {
					reason = cred.DenyReason
				}
				errx.WriteError(w, r, errx.Forbidden(reason))
				return
			}

			// 4. 校验该业务域专属 API IP 白名单
			if strings.TrimSpace(cred.IPWhitelist) != "" && !payutil.VerifyIPWhitelist(clientIP, cred.IPWhitelist) {
				errx.WriteError(w, r, errx.Forbidden("client ip not in merchant API whitelist"))
				return
			}

			// 5. 校验 RSA2 / HMAC-SHA256 签名
			canonical := BuildCanonicalString(r.Method, r.URL.Path, r.URL.RawQuery, tsStr, nonce, bodyBytes)
			if err := verifySignature(cred, canonical, sig); err != nil {
				errx.WriteError(w, r, errx.Unauthenticated("invalid OpenAPI signature"))
				return
			}

			// 6. 防重放 Nonce 原子占位（验签通过后再占位，防止伪造流量污染 Nonce 存储）
			nonceKey := fmt.Sprintf("gw:nonce:%d:%s:%s", scope, merchantNo, nonce)
			ok, err := nonceStore.TryAcquire(r.Context(), nonceKey, opts.MaxClockSkew*2)
			if err != nil {
				errx.WriteError(w, r, errx.Internal("replay protection check failed", err))
				return
			}
			if !ok {
				errx.WriteError(w, r, errx.Unauthenticated("duplicate request nonce"))
				return
			}

			ac := &AuthContext{
				MerchantID: cred.MerchantID,
				MerchantNo: cred.MerchantNo,
				AppID:      appID,
				Scope:      scope,
				ClientIP:   clientIP,
				GroupIDs:   cred.GroupIDs,
				AgentChain: cred.AgentChain,
			}
			next(w, r.WithContext(WithContext(r.Context(), ac)))
		}
	}
}

func verifySignature(cred *MerchantAPIAuth, canonical, sig string) error {
	if len(cred.Keys) > 0 {
		var lastErr error
		for _, k := range cred.Keys {
			if err := verifySingleKey(k.SignAlg, k.PublicKeyPEM, k.HMACSecret, canonical, sig); err == nil {
				return nil
			} else {
				lastErr = err
			}
		}
		if lastErr != nil {
			return lastErr
		}
		return errors.New("no valid signature matched")
	}
	return verifySingleKey(cred.SignAlg, cred.PublicKeyPEM, cred.HMACSecret, canonical, sig)
}

func verifySingleKey(signAlg, publicKeyPEM, hmacSecret, canonical, sig string) error {
	alg := strings.ToUpper(strings.TrimSpace(signAlg))
	if alg == "" {
		alg = SignAlgRSA2
	}
	switch alg {
	case SignAlgRSA2:
		if strings.TrimSpace(publicKeyPEM) == "" {
			return errors.New("empty rsa public key")
		}
		return crypto.VerifySHA256WithRSA(publicKeyPEM, []byte(canonical), sig)
	case SignAlgHMACSHA256:
		if strings.TrimSpace(hmacSecret) == "" {
			return errors.New("empty hmac secret")
		}
		if !crypto.VerifyHMACSHA256([]byte(hmacSecret), canonical, sig) {
			return errors.New("hmac signature mismatch")
		}
		return nil
	default:
		return fmt.Errorf("unsupported sign algorithm %q", alg)
	}
}

// MemoryNonceStore 提供进程内并发安全的防重放 Nonce 存储（适用于单实例联调与单元测试）。
type MemoryNonceStore struct {
	mu    sync.Mutex
	items map[string]time.Time
}

// NewMemoryNonceStore 创建进程内 Nonce 存储实例。
func NewMemoryNonceStore() *MemoryNonceStore {
	return &MemoryNonceStore{items: make(map[string]time.Time)}
}

// TryAcquire 原子占位 Nonce；若尚未过期且已存在则返回 false。
func (m *MemoryNonceStore) TryAcquire(_ context.Context, key string, ttl time.Duration) (bool, error) {
	now := time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	// 顺带惰性清理少量过期项，避免测试/低流量场景内存增长
	if len(m.items) > 1024 {
		for k, exp := range m.items {
			if !exp.After(now) {
				delete(m.items, k)
			}
		}
	}
	if exp, exists := m.items[key]; exists && exp.After(now) {
		return false, nil
	}
	m.items[key] = now.Add(ttl)
	return true, nil
}
