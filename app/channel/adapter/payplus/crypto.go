package payplus

import (
	"bytes"
	"crypto"
	"crypto/hmac"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"

	pkcrypto "github.com/charliswen/trade_go/pkg/crypto"
)

// PayinEnvelope 定义 PayPlus 代收 API 的混合加密请求外层报文。
type PayinEnvelope struct {
	ComponentX     string `json:"componentX"`     // RSA-OAEP-SHA512(64字符小写Hex AES-256密钥) 的 Base64
	ComponentY     string `json:"componentY"`     // RSA-OAEP-SHA512(24字符小写Hex 96位IV) 的 Base64
	ComponentDelta string `json:"componentDelta"` // Base64(iv(12B) || AES-256-GCM ciphertext || tag(16B))
}

// EncryptAESGCMBase64 使用 64 位小写 hex AES-256 密钥与 24 位小写 hex 12 字节 IV 加密明文，
// 按 PayPlus 协议输出 base64(iv(12B) || ciphertext || tag(16B))。
func EncryptAESGCMBase64(plaintext []byte, keyHex, ivHex string) (string, error) {
	keyBytes, err := hex.DecodeString(strings.TrimSpace(keyHex))
	if err != nil || len(keyBytes) != 32 {
		return "", fmt.Errorf("payplus: invalid 32-byte aes key hex")
	}
	ivBytes, err := hex.DecodeString(strings.TrimSpace(ivHex))
	if err != nil || len(ivBytes) != 12 {
		return "", fmt.Errorf("payplus: invalid 12-byte aes iv hex")
	}
	ctAndTag, err := pkcrypto.EncryptAESGCM(keyBytes, ivBytes, plaintext)
	if err != nil {
		return "", fmt.Errorf("payplus: aes-gcm encrypt: %w", err)
	}
	full := make([]byte, 0, len(ivBytes)+len(ctAndTag))
	full = append(full, ivBytes...)
	full = append(full, ctAndTag...)
	return base64.StdEncoding.EncodeToString(full), nil
}

// DecryptAESGCMBase64 按 PayPlus 协议解密 base64(iv(12B) || ciphertext || tag(16B))。
func DecryptAESGCMBase64(b64Cipher, keyHex string) ([]byte, error) {
	keyBytes, err := hex.DecodeString(strings.TrimSpace(keyHex))
	if err != nil || len(keyBytes) != 32 {
		return nil, fmt.Errorf("payplus: invalid 32-byte aes key hex")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64Cipher))
	if err != nil {
		return nil, fmt.Errorf("payplus: base64 decode delta: %w", err)
	}
	// 至少需要 12 字节 IV + 16 字节 GCM Tag
	if len(raw) < 28 {
		return nil, fmt.Errorf("payplus: ciphertext too short (%d bytes)", len(raw))
	}
	iv := raw[:12]
	ctAndTag := raw[12:]
	plain, err := pkcrypto.DecryptAESGCM(keyBytes, iv, ctAndTag)
	if err != nil {
		return nil, fmt.Errorf("payplus: aes-gcm decrypt: %w", err)
	}
	return plain, nil
}

// EncryptPayinEnvelope 为单笔 PayPlus 代收请求生成独立随机 AES-256 会话密钥与 96 位 IV，
// 加密业务 JSON 并用上游 RSA-2048 公钥（OAEPWithSHA512AndMGF1Padding）封装会话密钥与 IV。
func EncryptPayinEnvelope(publicKeyRaw string, payload any) (PayinEnvelope, string, []byte, error) {
	plainJSON, err := json.Marshal(payload)
	if err != nil {
		return PayinEnvelope{}, "", nil, fmt.Errorf("payplus: marshal payload: %w", err)
	}
	keyHex, err := pkcrypto.RandomHex(32)
	if err != nil {
		return PayinEnvelope{}, "", nil, fmt.Errorf("payplus: generate aes key: %w", err)
	}
	ivHex, err := pkcrypto.RandomHex(12)
	if err != nil {
		return PayinEnvelope{}, "", nil, fmt.Errorf("payplus: generate aes iv: %w", err)
	}

	delta, err := EncryptAESGCMBase64(plainJSON, keyHex, ivHex)
	if err != nil {
		return PayinEnvelope{}, "", nil, err
	}
	// PayPlus 协议要求 RSA-OAEP-SHA512 加密的是 hex 字符串的 UTF-8 字节（64B / 24B）
	compX, err := pkcrypto.EncryptRSAOAEP(publicKeyRaw, crypto.SHA512, []byte(keyHex))
	if err != nil {
		return PayinEnvelope{}, "", nil, fmt.Errorf("payplus: rsa-oaep-sha512 encrypt key: %w", err)
	}
	compY, err := pkcrypto.EncryptRSAOAEP(publicKeyRaw, crypto.SHA512, []byte(ivHex))
	if err != nil {
		return PayinEnvelope{}, "", nil, fmt.Errorf("payplus: rsa-oaep-sha512 encrypt iv: %w", err)
	}
	return PayinEnvelope{
		ComponentX:     compX,
		ComponentY:     compY,
		ComponentDelta: delta,
	}, keyHex, plainJSON, nil
}

// BuildPayoutSignPlain 构造 PayPlus 代付待签名明文（不含末尾 api_key）：
//   - isH5=false（旧版展平式）：递归展平嵌套 JSON 对象并用 "_" 拼接嵌套 Key，数组转紧凑 JSON 串，过滤空值，按 key ASCII 升序以 "&" 拼接；
//   - isH5=true（新版层级式）：保留第一层 key，嵌套对象按键字典序序列化为紧凑 JSON 串，数组保持原顺序转紧凑 JSON 串，过滤 null/空串，按 key ASCII 升序以 "&" 拼接。
func BuildPayoutSignPlain(args map[string]any, isH5 bool) string {
	flat := make(map[string]string, len(args))
	if isH5 {
		for k, v := range args {
			if s, ok := formatH5SignValue(v); ok {
				flat[k] = s
			}
		}
	} else {
		flattenSignArgs(args, "", flat)
	}

	keys := make([]string, 0, len(flat))
	for k := range flat {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+flat[k])
	}
	return strings.Join(parts, "&")
}

// SignPayoutArgs 计算 PayPlus 代付请求的 SHA-256 小写十六进制 Authorization 签名。
func SignPayoutArgs(args map[string]any, apiKey string, isH5 bool) string {
	plain := BuildPayoutSignPlain(args, isH5) + apiKey
	return pkcrypto.SHA256Hex([]byte(plain))
}

// VerifyPayoutCallbackSignature 使用常量时间比较校验 PayPlus 代付异步回调请求头 Authorization。
// 兼容 PayPlus 回调 JSON 中小数按原始字面量或固定 4 位小数（%.4f）参与签名、以及展平/层级两种规范（全过程零 float64）。
func VerifyPayoutCallbackSignature(rawBody []byte, authHeader, apiKey string) bool {
	gotSig := strings.ToLower(strings.TrimSpace(authHeader))
	if gotSig == "" || strings.TrimSpace(apiKey) == "" || len(rawBody) == 0 {
		return false
	}

	dec := json.NewDecoder(bytes.NewReader(rawBody))
	dec.UseNumber()
	var parsed map[string]any
	if err := dec.Decode(&parsed); err != nil || len(parsed) == 0 {
		return false
	}

	// 方式 1：按原始 JSON 数字字面量验签（展平式 + 层级式）
	for _, isH5 := range []bool{false, true} {
		expected := SignPayoutArgs(parsed, apiKey, isH5)
		if hmac.Equal([]byte(expected), []byte(gotSig)) {
			return true
		}
	}

	// 方式 2：兼容 PayPlus 回调携带小数金额时固定 4 位小数（%.4f）格式验签
	normalized := make(map[string]any, len(parsed))
	hasDecimal := false
	for k, v := range parsed {
		if num, ok := v.(json.Number); ok {
			s := num.String()
			if strings.Contains(s, ".") {
				if d, err := decimal.NewFromString(s); err == nil {
					normalized[k] = d.StringFixed(4)
					hasDecimal = true
					continue
				}
			}
		}
		normalized[k] = v
	}
	if hasDecimal {
		for _, isH5 := range []bool{false, true} {
			expected := SignPayoutArgs(normalized, apiKey, isH5)
			if hmac.Equal([]byte(expected), []byte(gotSig)) {
				return true
			}
		}
	}
	return false
}

func flattenSignArgs(src map[string]any, prefix string, dst map[string]string) {
	for k, v := range src {
		fullKey := k
		if prefix != "" {
			fullKey = prefix + "_" + k
		}
		if nested, ok := v.(map[string]any); ok {
			flattenSignArgs(nested, fullKey, dst)
			continue
		}
		if s, ok := formatScalarSignValue(v); ok {
			dst[fullKey] = s
		}
	}
}

func formatH5SignValue(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	switch t := v.(type) {
	case map[string]any:
		if len(t) == 0 {
			return "", false
		}
		// encoding/json 对 map[string]any 默认按 key 字典序紧凑输出，符合 PayPlus 新版两层签名规范
		b, err := json.Marshal(t)
		if err != nil {
			return "", false
		}
		return string(b), true
	case []string, []any, []int, []int64:
		b, err := json.Marshal(t)
		if err != nil || string(b) == "null" || string(b) == "[]" {
			return "", false
		}
		return string(b), true
	default:
		return formatScalarSignValue(v)
	}
}

func formatScalarSignValue(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	switch t := v.(type) {
	case string:
		if t == "" {
			return "", false
		}
		return t, true
	case bool:
		return strconv.FormatBool(t), true
	case int:
		return strconv.Itoa(t), true
	case int64:
		return strconv.FormatInt(t, 10), true
	case uint64:
		return strconv.FormatUint(t, 10), true
	case json.Number:
		s := t.String()
		if s == "" {
			return "", false
		}
		return s, true
	case decimal.Decimal:
		return t.String(), true
	case []string, []any, []int, []int64:
		b, err := json.Marshal(t)
		if err != nil || string(b) == "null" {
			return "", false
		}
		return string(b), true
	default:
		s := fmt.Sprintf("%v", v)
		if s == "" {
			return "", false
		}
		return s, true
	}
}
