package crypto

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"strings"
)

var (
	// ErrInvalidRSAKey 表示输入的 RSA 公钥或私钥格式无法识别或非 RSA 类型。
	ErrInvalidRSAKey = errors.New("crypto: invalid rsa key format")
	// ErrInvalidSignature 表示非对称签名校验不通过或签名解码失败。
	ErrInvalidSignature = errors.New("crypto: invalid rsa signature")
)

// ParseRSAPrivateKey 自动解析 RSA 私钥，兼容 PKCS#1 PEM、PKCS#8 PEM 以及常见支付平台后台导出的裸 Base64 密钥字符串。
func ParseRSAPrivateKey(raw string) (*rsa.PrivateKey, error) {
	der, err := decodeKeyBytes(raw)
	if err != nil {
		return nil, err
	}
	if key, err := x509.ParsePKCS1PrivateKey(der); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("%w: parse private key: %v", ErrInvalidRSAKey, err)
	}
	rsaKey, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%w: key is not RSA private key", ErrInvalidRSAKey)
	}
	return rsaKey, nil
}

// ParseRSAPublicKey 自动解析 RSA 公钥，兼容 PKIX PEM、PKCS#1 PEM 以及裸 Base64 公钥字符串。
func ParseRSAPublicKey(raw string) (*rsa.PublicKey, error) {
	der, err := decodeKeyBytes(raw)
	if err != nil {
		return nil, err
	}
	if parsed, err := x509.ParsePKIXPublicKey(der); err == nil {
		if rsaKey, ok := parsed.(*rsa.PublicKey); ok {
			return rsaKey, nil
		}
		return nil, fmt.Errorf("%w: key is not RSA public key", ErrInvalidRSAKey)
	}
	if key, err := x509.ParsePKCS1PublicKey(der); err == nil {
		return key, nil
	}
	return nil, fmt.Errorf("%w: unsupported public key encoding", ErrInvalidRSAKey)
}

// SignSHA256WithRSA 使用 RSA 私钥对明文执行 SHA256WithRSA（PKCS#1 v1.5）签名，返回标准 Base64 签名串。
// 广泛适用于 HaiPay 等跨境支付通道的请求签名。
func SignSHA256WithRSA(privateKeyRaw string, plaintext []byte) (string, error) {
	priv, err := ParseRSAPrivateKey(privateKeyRaw)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(plaintext)
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("crypto: rsa sign sha256: %w", err)
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

// VerifySHA256WithRSA 使用 RSA 公钥校验 Base64 编码的 SHA256WithRSA（PKCS#1 v1.5）签名。
func VerifySHA256WithRSA(publicKeyRaw string, plaintext []byte, base64Sig string) error {
	pub, err := ParseRSAPublicKey(publicKeyRaw)
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(base64Sig))
	if err != nil {
		return fmt.Errorf("%w: decode base64: %v", ErrInvalidSignature, err)
	}
	digest := sha256.Sum256(plaintext)
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidSignature, err)
	}
	return nil
}

// EncryptRSAOAEP 使用 RSA 公钥以 OAEP 填充加密明文（支持 crypto.SHA256 与 crypto.SHA512），返回 Base64 密文。
// 适用于 PayPlus 等采用 RSA-OAEP-SHA512 封装会话 AES 密钥的通道协议。
func EncryptRSAOAEP(publicKeyRaw string, hashAlg crypto.Hash, plaintext []byte) (string, error) {
	pub, err := ParseRSAPublicKey(publicKeyRaw)
	if err != nil {
		return "", err
	}
	h, err := newOAEPHash(hashAlg)
	if err != nil {
		return "", err
	}
	out, err := rsa.EncryptOAEP(h, rand.Reader, pub, plaintext, nil)
	if err != nil {
		return "", fmt.Errorf("crypto: rsa oaep encrypt: %w", err)
	}
	return base64.StdEncoding.EncodeToString(out), nil
}

// DecryptRSAOAEP 使用 RSA 私钥以 OAEP 填充解密 Base64 密文（支持 crypto.SHA256 与 crypto.SHA512）。
func DecryptRSAOAEP(privateKeyRaw string, hashAlg crypto.Hash, base64Cipher string) ([]byte, error) {
	priv, err := ParseRSAPrivateKey(privateKeyRaw)
	if err != nil {
		return nil, err
	}
	h, err := newOAEPHash(hashAlg)
	if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(base64Cipher))
	if err != nil {
		return nil, fmt.Errorf("%w: decode base64: %v", ErrInvalidCiphertext, err)
	}
	plain, err := rsa.DecryptOAEP(h, rand.Reader, priv, raw, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: rsa oaep decrypt: %v", ErrInvalidCiphertext, err)
	}
	return plain, nil
}

func newOAEPHash(alg crypto.Hash) (hash.Hash, error) {
	switch alg {
	case crypto.SHA256:
		return sha256.New(), nil
	case crypto.SHA512:
		return sha512.New(), nil
	default:
		return nil, fmt.Errorf("crypto: unsupported oaep hash %v", alg)
	}
}

// decodeKeyBytes 同时支持 PEM 块与去除空白后的裸 Base64 DER 编码密钥。
func decodeKeyBytes(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty key", ErrInvalidRSAKey)
	}
	if strings.Contains(trimmed, "-----BEGIN") {
		block, _ := pem.Decode([]byte(trimmed))
		if block == nil {
			return nil, fmt.Errorf("%w: invalid pem block", ErrInvalidRSAKey)
		}
		return block.Bytes, nil
	}
	// 去除换行和空格后按标准 Base64 解码裸 DER 密钥
	compact := strings.NewReplacer("\r", "", "\n", "", " ", "", "\t", "").Replace(trimmed)
	der, err := base64.StdEncoding.DecodeString(compact)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid base64 key: %v", ErrInvalidRSAKey, err)
	}
	return der, nil
}
