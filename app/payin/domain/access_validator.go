// Package domain 提供代收（PayIn）领域的纯逻辑校验、凭据编码生成与规则归一化函数，
// 不依赖数据库与网络，与代付（PayOut）领域物理隔离，便于离线单元测试全覆盖。
package domain

import (
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/charliswen/trade_go/pkg/crypto"
)

const (
	// SignAlgRSA2 代收 OpenAPI 标准非对称签名算法（SHA256WithRSA）。
	SignAlgRSA2 = "RSA2"
	// SignAlgHMACSHA256 代收 OpenAPI 标准对称签名算法（HMAC-SHA256）。
	SignAlgHMACSHA256 = "HMAC-SHA256"

	// EnvSandbox 沙盒环境标识。
	EnvSandbox int32 = 1
	// EnvProduction 生产环境标识。
	EnvProduction int32 = 2

	// KeyStatusActive 生效中的 API 密钥状态。
	KeyStatusActive int32 = 1
	// KeyStatusGrace 密钥轮换宽限期状态（新旧密钥同时允许验签）。
	KeyStatusGrace int32 = 2
	// KeyStatusDisabled 已停用的 API 密钥状态（不可再恢复启用）。
	KeyStatusDisabled int32 = 3

	// MinRSAPublicKeyBits 代收商户 RSA 公钥最小安全位数要求。
	MinRSAPublicKeyBits = 2048

	// DefaultPayinWebhookEvents 代收默认订阅的回调事件列表。
	DefaultPayinWebhookEvents = "PAYIN_SUCCESS,PAYIN_FAIL,REFUND,DISPUTE"
)

var allowedPayinWebhookEvents = map[string]struct{}{
	"PAYIN_SUCCESS": {},
	"PAYIN_FAIL":    {},
	"REFUND":        {},
	"PRE_DISPUTE":   {},
	"DISPUTE":       {},
}

// NormalizeSignAlg 校验并归一化代收 API 签名算法，仅允许标准协议 RSA2 与 HMAC-SHA256（拒绝旧 MD5）。
func NormalizeSignAlg(raw string) (string, error) {
	alg := strings.ToUpper(strings.TrimSpace(raw))
	switch alg {
	case SignAlgRSA2, SignAlgHMACSHA256:
		return alg, nil
	case "":
		return "", errors.New("sign_alg is required")
	default:
		return "", fmt.Errorf("unsupported sign_alg %q: only RSA2 and HMAC-SHA256 are allowed", raw)
	}
}

// ValidateAndNormalizeRSAPublicKey 解析代收商户 RSA 公钥（兼容 PEM 与裸 Base64），
// 强制校验模长不低于 2048 位，并重新编码为标准 PKIX PEM 块。
func ValidateAndNormalizeRSAPublicKey(raw string) (string, int, error) {
	pub, err := crypto.ParseRSAPublicKey(raw)
	if err != nil {
		return "", 0, fmt.Errorf("invalid rsa public_key: %w", err)
	}
	bits := pub.N.BitLen()
	if bits < MinRSAPublicKeyBits {
		return "", 0, fmt.Errorf("rsa public_key size %d bits is below minimum %d bits", bits, MinRSAPublicKeyBits)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "", 0, fmt.Errorf("marshal rsa public_key: %w", err)
	}
	pemText := strings.TrimSpace(string(pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: der,
	})))
	return pemText, bits, nil
}

// GenerateKeyNo 生成代收商户 API 密钥唯一编号（"PIK" + 16 位大写随机 Hex）。
func GenerateKeyNo() (string, error) {
	suffix, err := crypto.RandomHex(8)
	if err != nil {
		return "", fmt.Errorf("domain: generate payin key_no: %w", err)
	}
	return "PIK" + strings.ToUpper(suffix), nil
}

// GenerateHMACSecret 生成 256 位高熵随机 HMAC 对称密钥（64 位小写十六进制字符串）。
func GenerateHMACSecret() (string, error) {
	secret, err := crypto.RandomHex(32)
	if err != nil {
		return "", fmt.Errorf("domain: generate payin hmac secret: %w", err)
	}
	return secret, nil
}

// NormalizeEnv 校验并归一化环境标志，0 默认视为生产环境（2），仅允许 1（Sandbox）或 2（Production）。
func NormalizeEnv(env int32) (int32, error) {
	if env == 0 {
		return EnvProduction, nil
	}
	if env != EnvSandbox && env != EnvProduction {
		return 0, fmt.Errorf("invalid env %d: must be 1 (sandbox) or 2 (production)", env)
	}
	return env, nil
}

// ValidateKeyStatusTransition 校验代收 API 密钥状态流转合法性：
// 禁止无变化更新，且已停用（3）密钥严禁重新启用，轮换必须新建密钥。
func ValidateKeyStatusTransition(current, target int32) error {
	if target != KeyStatusActive && target != KeyStatusGrace && target != KeyStatusDisabled {
		return fmt.Errorf("invalid target_status %d: must be 1, 2 or 3", target)
	}
	if current == target {
		return errors.New("key is already in target_status")
	}
	if current == KeyStatusDisabled {
		return errors.New("disabled key cannot be reactivated; create a new key instead")
	}
	return nil
}

// ParseOptionalRFC3339 解析可选 UTC RFC3339 时间字符串，空串返回无效 sql.NullTime。
func ParseOptionalRFC3339(raw string) (sql.NullTime, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return sql.NullTime{}, nil
	}
	t, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return sql.NullTime{}, fmt.Errorf("invalid RFC3339 timestamp %q: %w", trimmed, err)
	}
	return sql.NullTime{Time: t.UTC(), Valid: true}, nil
}

// ValidateSingleIPOrCIDR 校验并归一化单条 IPv4/IPv6 地址或 CIDR 网段（拒绝多值分隔符与空白）。
func ValidateSingleIPOrCIDR(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("ip_addr is required")
	}
	if strings.ContainsAny(trimmed, ",; \t\r\n") {
		return "", errors.New("ip_addr must be a single IP or CIDR without separators")
	}
	if strings.Contains(trimmed, "/") {
		prefix, err := netip.ParsePrefix(trimmed)
		if err != nil {
			return "", fmt.Errorf("invalid CIDR %q: %w", trimmed, err)
		}
		return prefix.Masked().String(), nil
	}
	addr, err := netip.ParseAddr(trimmed)
	if err != nil || addr.Zone() != "" {
		return "", fmt.Errorf("invalid IP address %q", trimmed)
	}
	return addr.Unmap().String(), nil
}

// ValidateWebhookURL 校验回调 URL 合法性与传输安全约束：
// 生产强制 HTTPS；仅当 Host 为 localhost 或 127.0.0.1 时允许 HTTP 便于本地联调。
func ValidateWebhookURL(raw string, required bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if required {
			return "", errors.New("notify_url is required")
		}
		return "", nil
	}
	if len(trimmed) > 512 {
		return "", errors.New("webhook url exceeds 512 characters")
	}
	if strings.ContainsAny(trimmed, "\r\n") {
		return "", errors.New("webhook url contains invalid control characters")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("invalid webhook url %q", trimmed)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	switch scheme {
	case "https":
		return trimmed, nil
	case "http":
		if host == "127.0.0.1" || host == "localhost" {
			return trimmed, nil
		}
		return "", errors.New("webhook url must use https (http is only allowed for localhost/127.0.0.1)")
	default:
		return "", fmt.Errorf("unsupported webhook url scheme %q", u.Scheme)
	}
}

// NormalizeWebhookEvents 校验并保序去重代收订阅事件列表；为空时回落至代收默认事件集。
func NormalizeWebhookEvents(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultPayinWebhookEvents, nil
	}
	seen := make(map[string]struct{})
	out := make([]string, 0)
	for _, part := range strings.Split(trimmed, ",") {
		ev := strings.ToUpper(strings.TrimSpace(part))
		if ev == "" {
			continue
		}
		if _, ok := allowedPayinWebhookEvents[ev]; !ok {
			return "", fmt.Errorf("unsupported payin webhook event %q", ev)
		}
		if _, dup := seen[ev]; dup {
			continue
		}
		seen[ev] = struct{}{}
		out = append(out, ev)
	}
	if len(out) == 0 {
		return DefaultPayinWebhookEvents, nil
	}
	return strings.Join(out, ","), nil
}
