// Package crypto 提供版本化 AES-256-GCM 认证加密（支持主密钥无停机轮换）、HMAC-SHA256 签名验签与 SHA-256 摘要。
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

var (
	// ErrInvalidKey 密钥长度不为 32 字节（AES-256 要求）。
	ErrInvalidKey = errors.New("crypto: invalid key length (must be 32 bytes for AES-256)")
	// ErrInvalidCiphertext 密文格式非法或被篡改。
	ErrInvalidCiphertext = errors.New("crypto: malformed ciphertext")
	// ErrKeyVersionUnknown 密文携带的密钥版本号不在当前密钥环中。
	ErrKeyVersionUnknown = errors.New("crypto: unknown key version")
)

// SHA256Hex 计算字节切片的小写十六进制 SHA-256 摘要。
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SignHMACSHA256 计算小写十六进制 HMAC-SHA256 签名。
func SignHMACSHA256(key []byte, payload string) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyHMACSHA256 使用常量时间比较校验 HMAC-SHA256 签名，防止时序侧信道攻击。
func VerifyHMACSHA256(key []byte, payload, hexSig string) bool {
	expected := SignHMACSHA256(key, payload)
	return hmac.Equal([]byte(expected), []byte(strings.ToLower(strings.TrimSpace(hexSig))))
}

// VersionedAEAD 管理带版本号的 AES-256-GCM 加解密器，用于加密落库的上游通道 MID 凭据、
// 2FA 密钥、网络出口代理凭据与 IM 机器人 Token。
// 密文格式："<version>:<base64(nonce || ciphertext+tag)>"，版本号作为 AAD 参与完整性保护。
type VersionedAEAD struct {
	currentVersion string
	keys           map[string][]byte
}

// NewVersionedAEAD 初始化版本化加解密器；加密始终使用 currentVersion，解密兼容 keys 中的所有历史版本。
func NewVersionedAEAD(currentVersion string, keys map[string][]byte) (*VersionedAEAD, error) {
	if currentVersion == "" {
		return nil, errors.New("crypto: currentVersion is required")
	}
	copied := make(map[string][]byte, len(keys))
	for ver, k := range keys {
		if len(k) != 32 {
			return nil, fmt.Errorf("%w: version %s has %d bytes", ErrInvalidKey, ver, len(k))
		}
		buf := make([]byte, 32)
		copy(buf, k)
		copied[ver] = buf
	}
	if _, ok := copied[currentVersion]; !ok {
		return nil, fmt.Errorf("%w: %s", ErrKeyVersionUnknown, currentVersion)
	}
	return &VersionedAEAD{
		currentVersion: currentVersion,
		keys:           copied,
	}, nil
}

// Encrypt 使用当前版本密钥加密明文并返回带版本前缀的密文字符串。
func (v *VersionedAEAD) Encrypt(plaintext []byte) (string, error) {
	block, err := aes.NewCipher(v.keys[v.currentVersion])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, plaintext, []byte(v.currentVersion))
	return v.currentVersion + ":" + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt 按密文前缀定位对应版本密钥并执行认证解密。
func (v *VersionedAEAD) Decrypt(encoded string) ([]byte, error) {
	parts := strings.SplitN(strings.TrimSpace(encoded), ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, ErrInvalidCiphertext
	}
	ver, b64 := parts[0], parts[1]
	key, ok := v.keys[ver]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrKeyVersionUnknown, ver)
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, ErrInvalidCiphertext
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, ErrInvalidCiphertext
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, []byte(ver))
	if err != nil {
		return nil, err
	}
	return plaintext, nil
}

// ParseAES256Key 解析 32 字节原始密钥或 64 位十六进制编码密钥为 32 字节 AES-256 密钥切片。
func ParseAES256Key(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if len(s) == 64 {
		if decoded, err := hex.DecodeString(s); err == nil && len(decoded) == 32 {
			return decoded, nil
		}
	}
	if len(s) == 32 {
		return []byte(s), nil
	}
	return nil, ErrInvalidKey
}

// NewVersionedAEADFromMap 从版本化字符串密钥表构造 VersionedAEAD；当 rawKeys 为空且指定 fallbackEnvVar 时，
// 回退读取环境变量作为 "v1" 密钥。若最终无任何可用密钥，返回 (nil, nil) 允许服务在无密钥环时正常启动。
func NewVersionedAEADFromMap(currentVersion string, rawKeys map[string]string, fallbackEnvVar string) (*VersionedAEAD, error) {
	keys := make(map[string][]byte, len(rawKeys)+1)
	for ver, raw := range rawKeys {
		trimmedVer := strings.TrimSpace(ver)
		if trimmedVer == "" {
			return nil, fmt.Errorf("%w: empty version", ErrKeyVersionUnknown)
		}
		k, err := ParseAES256Key(raw)
		if err != nil {
			return nil, fmt.Errorf("crypto: invalid key for version %q: %w", trimmedVer, err)
		}
		keys[trimmedVer] = k
	}

	currentVer := strings.TrimSpace(currentVersion)
	if len(keys) == 0 && strings.TrimSpace(fallbackEnvVar) != "" {
		if envKey := strings.TrimSpace(os.Getenv(fallbackEnvVar)); envKey != "" {
			k, err := ParseAES256Key(envKey)
			if err != nil {
				return nil, fmt.Errorf("crypto: invalid %s: %w", fallbackEnvVar, err)
			}
			keys["v1"] = k
			if currentVer == "" {
				currentVer = "v1"
			}
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}

	if currentVer == "" {
		if _, ok := keys["v1"]; ok {
			currentVer = "v1"
		} else {
			versions := make([]string, 0, len(keys))
			for ver := range keys {
				versions = append(versions, ver)
			}
			sort.Strings(versions)
			currentVer = versions[0]
		}
	}
	return NewVersionedAEAD(currentVer, keys)
}
