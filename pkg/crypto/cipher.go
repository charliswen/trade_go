package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

// MD5Hex 计算小写十六进制 MD5 摘要（仅用于兼容上游支付通道或历史商户签名协议，不可用于密码存储）。
func MD5Hex(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

// MD5UpperHex 计算大写十六进制 MD5 摘要（常见于海外本地 PSP 及商户 API 签名）。
func MD5UpperHex(data []byte) string {
	return strings.ToUpper(MD5Hex(data))
}

// SHA512Hex 计算小写十六进制 SHA-512 摘要。
func SHA512Hex(data []byte) string {
	sum := sha512.Sum512(data)
	return hex.EncodeToString(sum[:])
}

// SignHMACSHA512 计算小写十六进制 HMAC-SHA512 签名。
func SignHMACSHA512(key []byte, payload string) string {
	mac := hmac.New(sha512.New, key)
	_, _ = mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyHMACSHA512 使用常量时间比较校验 HMAC-SHA512 签名。
func VerifyHMACSHA512(key []byte, payload, hexSig string) bool {
	expected := SignHMACSHA512(key, payload)
	return hmac.Equal([]byte(expected), []byte(strings.ToLower(strings.TrimSpace(hexSig))))
}

// RandomBytes 生成密码学安全的 n 字节随机切片（用于会话 AES 密钥、IV、Nonce 或分布式锁 Token）。
func RandomBytes(n int) ([]byte, error) {
	if n <= 0 {
		return nil, fmt.Errorf("crypto: random length must be positive")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// RandomHex 生成 byteLen 字节对应的密码学安全小写十六进制随机串（输出长度为 2*byteLen）。
func RandomHex(byteLen int) (string, error) {
	b, err := RandomBytes(byteLen)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// EncryptAESGCM 使用指定 AES 密钥（16/24/32 字节）与 12 字节 IV（Nonce）执行 AES-GCM 认证加密，
// 返回 ciphertext||tag 原始字节（适用于 PayPlus 等需单独传递 IV 与密文的上游通道）。
func EncryptAESGCM(key, iv, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(iv) != gcm.NonceSize() {
		return nil, fmt.Errorf("crypto: aes-gcm iv length must be %d bytes, got %d", gcm.NonceSize(), len(iv))
	}
	return gcm.Seal(nil, iv, plaintext, nil), nil
}

// DecryptAESGCM 使用指定 AES 密钥与 12 字节 IV 解密 AES-GCM 密文并验证认证标签。
func DecryptAESGCM(key, iv, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(iv) != gcm.NonceSize() {
		return nil, fmt.Errorf("crypto: aes-gcm iv length must be %d bytes, got %d", gcm.NonceSize(), len(iv))
	}
	plain, err := gcm.Open(nil, iv, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidCiphertext, err)
	}
	return plain, nil
}

// EncryptAESCBC 使用 AES-CBC + PKCS#7 填充加密明文（iv 必须为 16 字节，用于兼容部分传统银行或本地通道）。
func EncryptAESCBC(key, iv, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(iv) != aes.BlockSize {
		return nil, fmt.Errorf("crypto: aes-cbc iv length must be %d bytes, got %d", aes.BlockSize, len(iv))
	}
	padded := pkcs7Pad(plaintext, aes.BlockSize)
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, padded)
	return out, nil
}

// DecryptAESCBC 使用 AES-CBC 解密并校验去除 PKCS#7 填充。
func DecryptAESCBC(key, iv, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(iv) != aes.BlockSize {
		return nil, fmt.Errorf("crypto: aes-cbc iv length must be %d bytes, got %d", aes.BlockSize, len(iv))
	}
	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, ErrInvalidCiphertext
	}
	plain := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, ciphertext)
	return pkcs7Unpad(plain, aes.BlockSize)
}

// BuildSortedQuery 将参数 Map 按键名 ASCII 字典序升序拼接为 "k1=v1&k2=v2" 签名原串，
// 自动跳过 nil、空字符串以及 excludeKeys 中指定的键（如 "sign"、"sign_type"），
// 完整兼容 json.Number 与嵌套 JSON 对象序列化。
func BuildSortedQuery(params map[string]any, excludeKeys ...string) string {
	if len(params) == 0 {
		return ""
	}
	excluded := make(map[string]struct{}, len(excludeKeys))
	for _, k := range excludeKeys {
		excluded[k] = struct{}{}
	}

	keys := make([]string, 0, len(params))
	for k := range params {
		if _, skip := excluded[k]; skip {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := params[k]
		if v == nil {
			continue
		}
		strVal := formatSignValue(v)
		if strVal == "" {
			continue
		}
		parts = append(parts, k+"="+strVal)
	}
	return strings.Join(parts, "&")
}

func formatSignValue(v any) string {
	switch tv := v.(type) {
	case string:
		return tv
	case json.Number:
		return tv.String()
	case map[string]any, []any:
		if b, err := json.Marshal(tv); err == nil {
			return string(b)
		}
		return ""
	default:
		return fmt.Sprint(tv)
	}
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	padLen := blockSize - (len(data) % blockSize)
	padding := bytes.Repeat([]byte{byte(padLen)}, padLen)
	out := make([]byte, len(data)+padLen)
	copy(out, data)
	copy(out[len(data):], padding)
	return out
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, ErrInvalidCiphertext
	}
	padLen := int(data[len(data)-1])
	if padLen <= 0 || padLen > blockSize || padLen > len(data) {
		return nil, ErrInvalidCiphertext
	}
	for i := len(data) - padLen; i < len(data); i++ {
		if int(data[i]) != padLen {
			return nil, ErrInvalidCiphertext
		}
	}
	return data[:len(data)-padLen], nil
}
