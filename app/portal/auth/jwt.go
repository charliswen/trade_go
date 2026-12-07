// Package auth 提供商户门户（portal）零外部依赖的 HS256 JWT 签发、验签与 HTTP 会话隔离中间件。
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"trade_go/pkg/errx"
)

var (
	// ErrInvalidToken 表示 JWT 格式错误、签名不匹配或算法不被允许。
	ErrInvalidToken = errors.New("portal auth: invalid token")
	// ErrExpiredToken 表示 JWT 已过有效期。
	ErrExpiredToken = errors.New("portal auth: token expired")
)

type ctxKey struct{}

// Session 表示已通过商户门户鉴权的登录子账号会话载荷。
type Session struct {
	UserID     uint64 `json:"uid"`
	MerchantID uint64 `json:"mid"`
	MerchantNo string `json:"mno"`
	UserName   string `json:"usr"`
	RoleID     uint64 `json:"rid"`
	IsMaster   bool   `json:"mst"`
	IssuedAt   int64  `json:"iat"`
	ExpiresAt  int64  `json:"exp"`
	ClientIP   string `json:"-"`
}

// JWTManager 负责签发与验证商户门户 Bearer JWT（固定 HS256，防止 alg=none 降级攻击）。
type JWTManager struct {
	secret []byte
	ttl    time.Duration
	nowFn  func() time.Time
}

// NewJWTManager 构造商户门户 JWT 管理器；secret 长度不足 16 字节时直接拒绝以防弱密钥上线。
func NewJWTManager(secret string, ttl time.Duration) (*JWTManager, error) {
	trimmed := strings.TrimSpace(secret)
	if len(trimmed) < 16 {
		return nil, errors.New("portal auth: jwt secret must be at least 16 bytes")
	}
	if ttl <= 0 {
		ttl = 2 * time.Hour
	}
	return &JWTManager{
		secret: []byte(trimmed),
		ttl:    ttl,
		nowFn:  func() time.Time { return time.Now().UTC() },
	}, nil
}

// SetNowFunc 允许单元测试注入可控时钟。
func (m *JWTManager) SetNowFunc(fn func() time.Time) {
	if fn != nil {
		m.nowFn = fn
	}
}

// Issue 为指定商户子账号签发 HS256 JWT 及过期时间。
func (m *JWTManager) Issue(s Session) (string, time.Time, error) {
	now := m.nowFn().UTC()
	exp := now.Add(m.ttl)
	s.IssuedAt = now.Unix()
	s.ExpiresAt = exp.Unix()

	headerJSON := `{"alg":"HS256","typ":"JWT"}`
	payloadBytes, err := json.Marshal(s)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("portal auth: marshal claims: %w", err)
	}
	enc := base64.RawURLEncoding
	signingInput := enc.EncodeToString([]byte(headerJSON)) + "." + enc.EncodeToString(payloadBytes)
	sig := m.sign(signingInput)
	return signingInput + "." + enc.EncodeToString(sig), exp, nil
}

// Verify 校验 JWT 头部算法、签名完整性、有效期及必要商户归属字段。
func (m *JWTManager) Verify(token string) (*Session, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return nil, ErrInvalidToken
	}
	enc := base64.RawURLEncoding
	headerRaw, err := enc.DecodeString(parts[0])
	if err != nil {
		return nil, ErrInvalidToken
	}
	var hdr struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerRaw, &hdr); err != nil || hdr.Alg != "HS256" {
		return nil, ErrInvalidToken
	}

	gotSig, err := enc.DecodeString(parts[2])
	if err != nil {
		return nil, ErrInvalidToken
	}
	expectedSig := m.sign(parts[0] + "." + parts[1])
	if subtle.ConstantTimeCompare(gotSig, expectedSig) != 1 {
		return nil, ErrInvalidToken
	}

	payloadRaw, err := enc.DecodeString(parts[1])
	if err != nil {
		return nil, ErrInvalidToken
	}
	var sess Session
	if err := json.Unmarshal(payloadRaw, &sess); err != nil {
		return nil, ErrInvalidToken
	}
	if sess.MerchantID == 0 || sess.UserID == 0 || sess.ExpiresAt <= 0 {
		return nil, ErrInvalidToken
	}
	if m.nowFn().UTC().Unix() >= sess.ExpiresAt {
		return nil, ErrExpiredToken
	}
	return &sess, nil
}

// Middleware 校验 Authorization: Bearer <token> 并将商户会话注入请求上下文。
func (m *JWTManager) Middleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authz := strings.TrimSpace(r.Header.Get("Authorization"))
		if len(authz) < 8 || !strings.EqualFold(authz[:7], "Bearer ") {
			errx.WriteError(w, r, errx.Unauthenticated("missing bearer token"))
			return
		}
		sess, err := m.Verify(strings.TrimSpace(authz[7:]))
		if err != nil {
			if errors.Is(err, ErrExpiredToken) {
				errx.WriteError(w, r, errx.Unauthenticated("session token expired"))
				return
			}
			errx.WriteError(w, r, errx.Unauthenticated("invalid session token"))
			return
		}
		sess.ClientIP = ExtractClientIP(r)
		ctx := context.WithValue(r.Context(), ctxKey{}, sess)
		next(w, r.WithContext(ctx))
	}
}

// FromContext 从请求上下文提取当前已鉴权的商户门户会话。
func FromContext(ctx context.Context) (*Session, bool) {
	sess, ok := ctx.Value(ctxKey{}).(*Session)
	return sess, ok && sess != nil
}

// ExtractClientIP 从反代头或 RemoteAddr 提取客户端 IP。
func ExtractClientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if first, _, ok := strings.Cut(xff, ","); ok {
			return strings.TrimSpace(first)
		}
		return xff
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func (m *JWTManager) sign(input string) []byte {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(input))
	return mac.Sum(nil)
}
