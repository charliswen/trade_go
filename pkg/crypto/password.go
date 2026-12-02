package crypto

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	passwordSchemePBKDF2SHA256 = "pbkdf2_sha256"
	// DefaultPasswordIterations 对齐 OWASP 推荐的 PBKDF2-HMAC-SHA256 迭代次数（210,000 次）。
	DefaultPasswordIterations = 210_000
	passwordSaltBytes         = 16
	passwordKeyBytes          = 32
)

var (
	// ErrInvalidPasswordHash 表示存储的密码哈希格式损坏或不受支持。
	ErrInvalidPasswordHash = errors.New("crypto: invalid password hash format")
)

// HashPassword 使用 Go 标准库原生 PBKDF2-HMAC-SHA256 + 16 字节随机盐对明文密码进行抗暴力破解哈希。
// 输出格式："pbkdf2_sha256$<iterations>$<base64_salt>$<base64_dk>"，支持未来无感升级迭代次数。
func HashPassword(password string) (string, error) {
	return HashPasswordWithIterations(password, DefaultPasswordIterations)
}

// HashPasswordWithIterations 允许指定迭代次数执行 PBKDF2-HMAC-SHA256 哈希（单测可传入较低次数加速）。
func HashPasswordWithIterations(password string, iterations int) (string, error) {
	if password == "" {
		return "", errors.New("crypto: password must not be empty")
	}
	if iterations < 1000 {
		return "", errors.New("crypto: password iterations too low (min 1000)")
	}
	salt, err := RandomBytes(passwordSaltBytes)
	if err != nil {
		return "", fmt.Errorf("crypto: generate password salt: %w", err)
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, iterations, passwordKeyBytes)
	if err != nil {
		return "", fmt.Errorf("crypto: pbkdf2 derive key: %w", err)
	}
	return fmt.Sprintf("%s$%d$%s$%s",
		passwordSchemePBKDF2SHA256,
		iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(dk),
	), nil
}

// VerifyPassword 使用常量时间比较校验明文密码是否匹配已落库的 PBKDF2-HMAC-SHA256 哈希串。
func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(strings.TrimSpace(encoded), "$")
	if len(parts) != 4 || parts[0] != passwordSchemePBKDF2SHA256 {
		return false, ErrInvalidPasswordHash
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < 1000 {
		return false, ErrInvalidPasswordHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false, ErrInvalidPasswordHash
	}
	expectedDK, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(expectedDK) == 0 {
		return false, ErrInvalidPasswordHash
	}
	actualDK, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(expectedDK))
	if err != nil {
		return false, err
	}
	return hmac.Equal(actualDK, expectedDK), nil
}
