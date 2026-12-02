// Package totp 提供符合 RFC 6238 标准的 Google Authenticator（TOTP）二次验证工具：
// 密码学真随机 Base32 密钥生成、6 位动态码生成、支持 ±N 时间步长防漂移常量时间校验，
// 以及标准 otpauth:// URI 构造（由前端本地绘制二维码，严禁将密钥传给外部二维码服务）。
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultPeriodSeconds 为标准 TOTP 单时间步长（30 秒）。
	DefaultPeriodSeconds int64 = 30
	// DefaultDigits 为标准 Google Authenticator 验证码位数（6 位）。
	DefaultDigits = 6
	// DefaultSkewSteps 为默认允许的前后时间步长偏移（1 表示允许 ±30 秒时钟漂移）。
	DefaultSkewSteps = 1
	// defaultSecretBytes 为 RFC 4226/6238 推荐的 160 位（20 字节）随机密钥长度。
	defaultSecretBytes = 20
)

var (
	// ErrInvalidSecret 表示 TOTP Base32 密钥为空或编码非法。
	ErrInvalidSecret = errors.New("totp: invalid base32 secret")
)

var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateSecret 生成密码学安全的 20 字节无填充大写 Base32 TOTP 密钥（32 字符）。
func GenerateSecret() (string, error) {
	buf := make([]byte, defaultSecretBytes)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("totp: generate random secret: %w", err)
	}
	return base32NoPad.EncodeToString(buf), nil
}

// GenerateCode 根据 Base32 密钥与指定时刻（零值默认当前 UTC）计算 6 位 TOTP 动态验证码。
func GenerateCode(secret string, at time.Time) (string, error) {
	key, err := decodeSecret(secret)
	if err != nil {
		return "", err
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	counter := uint64(at.UTC().Unix() / DefaultPeriodSeconds)
	return computeHOTP(key, counter), nil
}

// VerifyCode 校验用户输入的 6 位 TOTP 验证码是否有效；skewSteps < 0 时默认使用 DefaultSkewSteps（±1 步长）。
// 使用常量时间比较防止时序侧信道攻击。
func VerifyCode(secret, code string, at time.Time, skewSteps int) (bool, error) {
	key, err := decodeSecret(secret)
	if err != nil {
		return false, err
	}
	trimmedCode := strings.TrimSpace(code)
	if len(trimmedCode) != DefaultDigits {
		return false, nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if skewSteps < 0 {
		skewSteps = DefaultSkewSteps
	}

	baseStep := at.UTC().Unix() / DefaultPeriodSeconds
	matched := 0
	for offset := -int64(skewSteps); offset <= int64(skewSteps); offset++ {
		step := baseStep + offset
		if step < 0 {
			continue
		}
		candidate := computeHOTP(key, uint64(step))
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(trimmedCode)) == 1 {
			matched = 1
		}
	}
	return matched == 1, nil
}

// BuildOTPAuthURI 生成标准 otpauth://totp/ 绑定链接，供商户端/运营后台前端本地生成二维码展示。
func BuildOTPAuthURI(issuer, account, secret string) string {
	iss := strings.TrimSpace(issuer)
	acc := strings.TrimSpace(account)
	sec := normalizeSecret(secret)

	label := acc
	if iss != "" {
		label = iss + ":" + acc
	}
	q := url.Values{}
	q.Set("secret", sec)
	if iss != "" {
		q.Set("issuer", iss)
	}
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")

	u := &url.URL{
		Scheme:   "otpauth",
		Host:     "totp",
		Path:     "/" + label,
		RawQuery: q.Encode(),
	}
	return u.String()
}

func computeHOTP(key []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)

	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0F
	truncated := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7FFFFFFF
	return fmt.Sprintf("%06d", truncated%1_000_000)
}

func normalizeSecret(secret string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "=", "").Replace(strings.TrimSpace(secret)))
}

func decodeSecret(secret string) ([]byte, error) {
	norm := normalizeSecret(secret)
	if norm == "" {
		return nil, fmt.Errorf("%w: empty secret", ErrInvalidSecret)
	}
	key, err := base32NoPad.DecodeString(norm)
	if err != nil || len(key) == 0 {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSecret, err)
	}
	return key, nil
}
