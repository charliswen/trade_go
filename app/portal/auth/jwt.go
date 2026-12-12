// Package auth 提供商户门户（portal）零外部依赖的 HS256 JWT 签发、验签、PCI Req 8.2.8 空闲超时（15 分钟）与秒级会话吊销中间件。
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	red "github.com/redis/go-redis/v9"

	"trade_go/pkg/errx"
	"trade_go/pkg/payutil"
)

const defaultIdleTimeout = 15 * time.Minute // PCI DSS Req 8.2.8：交互式会话空闲 15 分钟必须自动重新认证

var (
	// ErrInvalidToken 表示 JWT 格式错误、签名不匹配或算法不被允许。
	ErrInvalidToken = errors.New("portal auth: invalid token")
	// ErrExpiredToken 表示 JWT 已过有效期。
	ErrExpiredToken = errors.New("portal auth: token expired")
	// ErrIdleTimeout 表示会话超过 15 分钟无操作（PCI DSS Req 8.2.8 空闲锁定）。
	ErrIdleTimeout = errors.New("portal auth: session idle timeout exceeded")
	// ErrSessionRevoked 表示令牌或该子账号的全部历史会话已被立即吊销（如改密、登出、冻结）。
	ErrSessionRevoked = errors.New("portal auth: session revoked")
)

type ctxKey struct{}

// Session 表示已通过商户门户鉴权的登录子账号会话载荷。
type Session struct {
	SessionID     string `json:"jti,omitempty"`
	UserID        uint64 `json:"uid"`
	MerchantID    uint64 `json:"mid"`
	MerchantNo    string `json:"mno"`
	UserName      string `json:"usr"`
	RoleID        uint64 `json:"rid"`
	IsMaster      bool   `json:"mst"`
	MustChangePwd bool   `json:"mcp,omitempty"`
	IssuedAt      int64  `json:"iat"`
	ExpiresAt     int64  `json:"exp"`
	ClientIP      string `json:"-"`
}

// SessionStore 定义商户门户会话空闲活跃度与即时吊销状态存储（生产多副本部署接入 Redis，单机/单测使用内存实现）。
type SessionStore interface {
	InitSession(ctx context.Context, jti string, now time.Time, idleTTL time.Duration) error
	TouchIfActive(ctx context.Context, jti string, now time.Time, idleTTL time.Duration) (bool, error)
	RevokeSession(ctx context.Context, jti string, ttl time.Duration) error
	IsSessionRevoked(ctx context.Context, jti string) (bool, error)
	RevokeUserBefore(ctx context.Context, userID uint64, cutoffUnix int64, ttl time.Duration) error
	UserRevokedBefore(ctx context.Context, userID uint64) (int64, error)
}

// MemorySessionStore 为开发与单元测试提供并发安全的内存会话状态存储。
type MemorySessionStore struct {
	mu           sync.Mutex
	activeUntil  map[string]time.Time
	revokedJTI   map[string]time.Time
	userCutoffAt map[uint64]int64
}

// NewMemorySessionStore 创建默认内存会话状态存储。
func NewMemorySessionStore() *MemorySessionStore {
	return &MemorySessionStore{
		activeUntil:  make(map[string]time.Time),
		revokedJTI:   make(map[string]time.Time),
		userCutoffAt: make(map[uint64]int64),
	}
}

func (s *MemorySessionStore) InitSession(_ context.Context, jti string, now time.Time, idleTTL time.Duration) error {
	if jti == "" || idleTTL <= 0 {
		return nil
	}
	s.mu.Lock()
	s.activeUntil[jti] = now.Add(idleTTL)
	s.mu.Unlock()
	return nil
}

func (s *MemorySessionStore) TouchIfActive(_ context.Context, jti string, now time.Time, idleTTL time.Duration) (bool, error) {
	if jti == "" || idleTTL <= 0 {
		return true, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.activeUntil[jti]
	if !ok {
		return false, nil
	}
	if now.After(exp) {
		delete(s.activeUntil, jti)
		return false, nil
	}
	s.activeUntil[jti] = now.Add(idleTTL)
	return true, nil
}

func (s *MemorySessionStore) RevokeSession(_ context.Context, jti string, ttl time.Duration) error {
	if jti == "" {
		return nil
	}
	s.mu.Lock()
	delete(s.activeUntil, jti)
	s.revokedJTI[jti] = time.Now().UTC().Add(ttl)
	s.mu.Unlock()
	return nil
}

func (s *MemorySessionStore) IsSessionRevoked(_ context.Context, jti string) (bool, error) {
	if jti == "" {
		return false, nil
	}
	s.mu.Lock()
	_, ok := s.revokedJTI[jti]
	s.mu.Unlock()
	return ok, nil
}

func (s *MemorySessionStore) RevokeUserBefore(_ context.Context, userID uint64, cutoffUnix int64, _ time.Duration) error {
	if userID == 0 {
		return nil
	}
	s.mu.Lock()
	if prev, ok := s.userCutoffAt[userID]; !ok || cutoffUnix > prev {
		s.userCutoffAt[userID] = cutoffUnix
	}
	s.mu.Unlock()
	return nil
}

func (s *MemorySessionStore) UserRevokedBefore(_ context.Context, userID uint64) (int64, error) {
	if userID == 0 {
		return 0, nil
	}
	s.mu.Lock()
	v := s.userCutoffAt[userID]
	s.mu.Unlock()
	return v, nil
}

// RedisSessionStore 基于分布式 Redis 实现多副本共享的 15 分钟空闲滑动过期与秒级会话吊销。
type RedisSessionStore struct {
	client red.UniversalClient
}

// NewRedisSessionStore 创建分布式 Redis 会话存储。
func NewRedisSessionStore(addrs []string, password string) *RedisSessionStore {
	uc := red.NewUniversalClient(&red.UniversalOptions{
		Addrs:    addrs,
		Password: password,
	})
	return &RedisSessionStore{client: uc}
}

// Ping 探测底层 Redis 存活状态供 /readyz 探针调用。
func (r *RedisSessionStore) Ping(ctx context.Context) error {
	if r == nil || r.client == nil {
		return errors.New("portal auth: nil redis session store")
	}
	return r.client.Ping(ctx).Err()
}

func (r *RedisSessionStore) InitSession(ctx context.Context, jti string, _ time.Time, idleTTL time.Duration) error {
	if jti == "" || idleTTL <= 0 {
		return nil
	}
	return r.client.Set(ctx, "portal:sess:idle:"+jti, "1", idleTTL).Err()
}

func (r *RedisSessionStore) TouchIfActive(ctx context.Context, jti string, _ time.Time, idleTTL time.Duration) (bool, error) {
	if jti == "" || idleTTL <= 0 {
		return true, nil
	}
	key := "portal:sess:idle:" + jti
	ok, err := r.client.Expire(ctx, key, idleTTL).Result()
	if err != nil {
		return false, err
	}
	return ok, nil
}

func (r *RedisSessionStore) RevokeSession(ctx context.Context, jti string, ttl time.Duration) error {
	if jti == "" {
		return nil
	}
	if ttl <= 0 {
		ttl = 2 * time.Hour
	}
	_ = r.client.Del(ctx, "portal:sess:idle:"+jti).Err()
	return r.client.Set(ctx, "portal:sess:revoked:"+jti, "1", ttl).Err()
}

func (r *RedisSessionStore) IsSessionRevoked(ctx context.Context, jti string) (bool, error) {
	if jti == "" {
		return false, nil
	}
	cnt, err := r.client.Exists(ctx, "portal:sess:revoked:"+jti).Result()
	if err != nil {
		return false, err
	}
	return cnt > 0, nil
}

func (r *RedisSessionStore) RevokeUserBefore(ctx context.Context, userID uint64, cutoffUnix int64, ttl time.Duration) error {
	if userID == 0 {
		return nil
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	key := "portal:user:revoked_before:" + strconv.FormatUint(userID, 10)
	return r.client.Set(ctx, key, strconv.FormatInt(cutoffUnix, 10), ttl).Err()
}

func (r *RedisSessionStore) UserRevokedBefore(ctx context.Context, userID uint64) (int64, error) {
	if userID == 0 {
		return 0, nil
	}
	key := "portal:user:revoked_before:" + strconv.FormatUint(userID, 10)
	raw, err := r.client.Get(ctx, key).Result()
	if errors.Is(err, red.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
}

// JWTManager 负责签发与验证商户门户 Bearer JWT（固定 HS256，支持 15 分钟空闲超时与秒级会话吊销）。
type JWTManager struct {
	secret      []byte
	ttl         time.Duration
	idleTimeout time.Duration
	store       SessionStore
	nowFn       func() time.Time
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
		secret:      []byte(trimmed),
		ttl:         ttl,
		idleTimeout: defaultIdleTimeout,
		store:       NewMemorySessionStore(),
		nowFn:       func() time.Time { return time.Now().UTC() },
	}, nil
}

// SetNowFunc 允许单元测试注入可控时钟。
func (m *JWTManager) SetNowFunc(fn func() time.Time) {
	if fn != nil {
		m.nowFn = fn
	}
}

// SetIdleTimeout 配置空闲超时时间（PCI Req 8.2.8 要求生产不超过 15 分钟）。
func (m *JWTManager) SetIdleTimeout(d time.Duration) {
	if d > 0 {
		m.idleTimeout = d
	}
}

// SetSessionStore 替换会话状态存储（生产多副本部署时注入 RedisSessionStore）。
func (m *JWTManager) SetSessionStore(store SessionStore) {
	if store != nil {
		m.store = store
	}
}

// Issue 为指定商户子账号签发 HS256 JWT 及过期时间，并在会话存储中注册空闲超时窗口。
func (m *JWTManager) Issue(s Session) (string, time.Time, error) {
	now := m.nowFn().UTC()
	exp := now.Add(m.ttl)
	if strings.TrimSpace(s.SessionID) == "" {
		s.SessionID = randomSessionID()
	}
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
	if m.store != nil {
		_ = m.store.InitSession(context.Background(), s.SessionID, now, m.idleTimeout)
	}
	return signingInput + "." + enc.EncodeToString(sig), exp, nil
}

// RevokeSession 立即吊销单个会话令牌（用于登出）。
func (m *JWTManager) RevokeSession(ctx context.Context, jti string) error {
	if m.store == nil || strings.TrimSpace(jti) == "" {
		return nil
	}
	return m.store.RevokeSession(ctx, jti, m.ttl)
}

// RevokeUserSessions 立即吊销指定子账号在当前时刻及之前签发的全部历史会话（用于改密、冻结、强退）。
func (m *JWTManager) RevokeUserSessions(ctx context.Context, userID uint64) error {
	if m.store == nil || userID == 0 {
		return nil
	}
	return m.store.RevokeUserBefore(ctx, userID, m.nowFn().UTC().Unix(), m.ttl+time.Minute)
}

// Verify 校验 JWT 头部算法、签名完整性、绝对有效期及必要商户归属字段。
func (m *JWTManager) Verify(token string) (*Session, error) {
	return m.VerifyContext(context.Background(), token)
}

// VerifyContext 在签名与绝对有效期校验之外，强制校验会话吊销状态与 PCI 15 分钟空闲超时滑动窗口。
func (m *JWTManager) VerifyContext(ctx context.Context, token string) (*Session, error) {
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
	now := m.nowFn().UTC()
	if now.Unix() >= sess.ExpiresAt {
		return nil, ErrExpiredToken
	}

	// 检查秒级吊销与 15 分钟空闲超时窗口
	if m.store != nil {
		if sess.SessionID != "" {
			if revoked, rErr := m.store.IsSessionRevoked(ctx, sess.SessionID); rErr == nil && revoked {
				return nil, ErrSessionRevoked
			}
		}
		if cutoff, uErr := m.store.UserRevokedBefore(ctx, sess.UserID); uErr == nil && cutoff > 0 && sess.IssuedAt <= cutoff {
			return nil, ErrSessionRevoked
		}
		if sess.SessionID != "" && m.idleTimeout > 0 {
			active, tErr := m.store.TouchIfActive(ctx, sess.SessionID, now, m.idleTimeout)
			if tErr != nil || !active {
				return nil, ErrIdleTimeout
			}
		}
	}
	return &sess, nil
}

// Middleware 校验 Authorization: Bearer <token>、吊销状态与 15 分钟空闲超时，并将商户会话注入请求上下文。
func (m *JWTManager) Middleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authz := strings.TrimSpace(r.Header.Get("Authorization"))
		if len(authz) < 8 || !strings.EqualFold(authz[:7], "Bearer ") {
			errx.WriteError(w, r, errx.Unauthenticated("missing bearer token"))
			return
		}
		sess, err := m.VerifyContext(r.Context(), strings.TrimSpace(authz[7:]))
		if err != nil {
			switch {
			case errors.Is(err, ErrExpiredToken):
				errx.WriteError(w, r, errx.Unauthenticated("session token expired"))
			case errors.Is(err, ErrIdleTimeout):
				errx.WriteError(w, r, errx.Unauthenticated("session idle timeout exceeded"))
			case errors.Is(err, ErrSessionRevoked):
				errx.WriteError(w, r, errx.Unauthenticated("session has been revoked"))
			default:
				errx.WriteError(w, r, errx.Unauthenticated("invalid session token"))
			}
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

// ExtractClientIP 通过可信代理链抗伪造地提取真实客户端 IP（防止直连公网客户端伪造 X-Forwarded-For 绕过门户白名单）。
func ExtractClientIP(r *http.Request) string {
	return payutil.ExtractTrustedClientIP(r)
}

func (m *JWTManager) sign(input string) []byte {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(input))
	return mac.Sum(nil)
}

func randomSessionID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UTC().UnixNano(), 16)
	}
	return hex.EncodeToString(b[:])
}
