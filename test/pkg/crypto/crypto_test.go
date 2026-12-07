package crypto_test

import (
	"bytes"
	stdcrypto "crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strings"
	"testing"

	"github.com/charliswen/trade_go/pkg/crypto"
)

// TestVersionedAEADRotation 验证带版本前缀的 AES-256-GCM 加解密在密钥从 v1 平滑轮换到 v2 后，
// 仍可无损解密历史 v1 密文。
func TestVersionedAEADRotation(t *testing.T) {
	k1 := bytes.Repeat([]byte("a"), 32)
	k2 := bytes.Repeat([]byte("b"), 32)

	encV1, err := crypto.NewVersionedAEAD("v1", map[string][]byte{"v1": k1})
	if err != nil {
		t.Fatalf("NewVersionedAEAD v1: %v", err)
	}
	ct, err := encV1.Encrypt([]byte("mid-secret-key"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if !strings.HasPrefix(ct, "v1:") {
		t.Fatalf("expected v1 prefix, got %s", ct)
	}

	encV2, err := crypto.NewVersionedAEAD("v2", map[string][]byte{"v1": k1, "v2": k2})
	if err != nil {
		t.Fatalf("NewVersionedAEAD v2: %v", err)
	}
	pt, err := encV2.Decrypt(ct)
	if err != nil {
		t.Fatalf("Decrypt v1 with rotated keyring: %v", err)
	}
	if string(pt) != "mid-secret-key" {
		t.Fatalf("unexpected plaintext: %q", string(pt))
	}
}

// TestRSASignVerifyAndOAEP 验证 PKCS#1/PKCS#8 PEM 与裸 Base64 密钥解析、SHA256WithRSA 签名验签、
// 以及 RSA-OAEP-SHA256 / SHA512 加解密（覆盖 HaiPay 与 PayPlus 核心非对称协议）。
func TestRSASignVerifyAndOAEP(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	pkcs1PrivPEM := string(pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	}))
	pkcs8DER, _ := x509.MarshalPKCS8PrivateKey(key)
	barePrivB64 := base64.StdEncoding.EncodeToString(pkcs8DER)

	pkixPubDER, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	pubPEM := string(pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pkixPubDER,
	}))
	barePubB64 := base64.StdEncoding.EncodeToString(pkixPubDER)

	// 1. PKCS#1 PEM 签名 + 裸 Base64 公钥验签
	msg := []byte("amount=100.00&appId=1054&orderId=M001&key=biz_secret")
	sig, err := crypto.SignSHA256WithRSA(pkcs1PrivPEM, msg)
	if err != nil {
		t.Fatalf("SignSHA256WithRSA: %v", err)
	}
	if err := crypto.VerifySHA256WithRSA(barePubB64, msg, sig); err != nil {
		t.Fatalf("VerifySHA256WithRSA failed: %v", err)
	}
	// 篡改报文后验签必须失败
	if err := crypto.VerifySHA256WithRSA(pubPEM, []byte("tampered"), sig); !errors.Is(err, crypto.ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature on tampered message, got %v", err)
	}

	// 2. RSA-OAEP-SHA512 加密（PayPlus 模式）+ 裸 Base64 PKCS#8 私钥解密
	sessionKey := []byte("0123456789abcdef0123456789abcdef")
	cipherB64, err := crypto.EncryptRSAOAEP(barePubB64, stdcrypto.SHA512, sessionKey)
	if err != nil {
		t.Fatalf("EncryptRSAOAEP SHA512: %v", err)
	}
	plain, err := crypto.DecryptRSAOAEP(barePrivB64, stdcrypto.SHA512, cipherB64)
	if err != nil || !bytes.Equal(plain, sessionKey) {
		t.Fatalf("DecryptRSAOAEP SHA512 failed: plain=%q err=%v", plain, err)
	}
}

// TestSymmetricCiphersHashAndSortedQuery 验证原生 AES-256-GCM、AES-CBC(PKCS7)、MD5/SHA512/HMAC-SHA512
// 及 ASCII 字典序非空参数拼串签名工具。
func TestSymmetricCiphersHashAndSortedQuery(t *testing.T) {
	key, _ := crypto.RandomBytes(32)
	iv12, _ := crypto.RandomBytes(12)
	iv16, _ := crypto.RandomBytes(16)
	plaintext := []byte(`{"orderId":"PO261202001","amount":"250.00"}`)

	// AES-256-GCM 往返与篡改检测
	gcmCT, err := crypto.EncryptAESGCM(key, iv12, plaintext)
	if err != nil {
		t.Fatalf("EncryptAESGCM: %v", err)
	}
	gcmPT, err := crypto.DecryptAESGCM(key, iv12, gcmCT)
	if err != nil || !bytes.Equal(gcmPT, plaintext) {
		t.Fatalf("DecryptAESGCM failed: pt=%q err=%v", gcmPT, err)
	}
	gcmCT[0] ^= 0xFF
	if _, err := crypto.DecryptAESGCM(key, iv12, gcmCT); !errors.Is(err, crypto.ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext on tampered GCM, got %v", err)
	}

	// AES-CBC(PKCS7) 往返
	cbcCT, err := crypto.EncryptAESCBC(key, iv16, plaintext)
	if err != nil {
		t.Fatalf("EncryptAESCBC: %v", err)
	}
	cbcPT, err := crypto.DecryptAESCBC(key, iv16, cbcCT)
	if err != nil || !bytes.Equal(cbcPT, plaintext) {
		t.Fatalf("DecryptAESCBC failed: pt=%q err=%v", cbcPT, err)
	}

	// MD5 / SHA512 / HMAC-SHA512
	if len(crypto.MD5UpperHex([]byte("abc"))) != 32 || len(crypto.SHA512Hex([]byte("abc"))) != 128 {
		t.Fatal("unexpected md5/sha512 hex length")
	}
	mac := crypto.SignHMACSHA512([]byte("secret"), "payload")
	if !crypto.VerifyHMACSHA512([]byte("secret"), "payload", strings.ToUpper(mac)) {
		t.Fatal("expected HMAC-SHA512 verify to pass")
	}

	// BuildSortedQuery 跳过空值、nil 和 sign 字段，并按 ASCII 排序
	qs := crypto.BuildSortedQuery(map[string]any{
		"sign":      "should_skip",
		"empty":     "",
		"nilVal":    nil,
		"orderId":   "M001",
		"appId":     json.Number("1054"),
		"amount":    "99.50",
		"sign_type": "RSA2",
	}, "sign", "sign_type")
	if qs != "amount=99.50&appId=1054&orderId=M001" {
		t.Fatalf("unexpected sorted query: %q", qs)
	}
}

// TestPasswordHashAndVerify 验证 PBKDF2-HMAC-SHA256 随机盐唯一性、正确密码校验通过、错误密码拒绝与损坏格式报错。
func TestPasswordHashAndVerify(t *testing.T) {
	h1, err := crypto.HashPasswordWithIterations("S3cureP@ss!", 10000)
	if err != nil {
		t.Fatalf("HashPasswordWithIterations: %v", err)
	}
	h2, err := crypto.HashPasswordWithIterations("S3cureP@ss!", 10000)
	if err != nil {
		t.Fatalf("HashPasswordWithIterations #2: %v", err)
	}
	if h1 == h2 {
		t.Fatal("expected random salt to produce distinct hashes for identical passwords")
	}

	if ok, err := crypto.VerifyPassword("S3cureP@ss!", h1); err != nil || !ok {
		t.Fatalf("expected valid password verify, ok=%v err=%v", ok, err)
	}
	if ok, err := crypto.VerifyPassword("WrongPass!", h1); err != nil || ok {
		t.Fatalf("expected wrong password rejected, ok=%v err=%v", ok, err)
	}
	if _, err := crypto.VerifyPassword("S3cureP@ss!", "corrupted$hash"); !errors.Is(err, crypto.ErrInvalidPasswordHash) {
		t.Fatalf("expected ErrInvalidPasswordHash, got %v", err)
	}
}

// TestNewVersionedAEADFromMap 验证从配置 Map 与环境变量回退构造 VersionedAEAD 的规则：
// 支持 64 位 Hex 与 32 字节原始密钥、空配置返回 nil、未指定 currentVersion 时确定性选取版本及非法长度报错。
func TestNewVersionedAEADFromMap(t *testing.T) {
	// 1. 空配置且环境变量为空时返回 (nil, nil)
	t.Setenv("TEST_PAYIN_CRED_KEY_EMPTY", "")
	aead, err := crypto.NewVersionedAEADFromMap("", nil, "TEST_PAYIN_CRED_KEY_EMPTY")
	if err != nil || aead != nil {
		t.Fatalf("expected (nil, nil), got aead=%v err=%v", aead, err)
	}

	// 2. 64 位 Hex + 32 字节混合配置，未指定 currentVersion 时优先选 v1
	hexKey := strings.Repeat("ab", 32)
	rawKey := strings.Repeat("Z", 32)
	aead, err = crypto.NewVersionedAEADFromMap("", map[string]string{
		"v2": rawKey,
		"v1": hexKey,
	}, "")
	if err != nil || aead == nil {
		t.Fatalf("NewVersionedAEADFromMap failed: aead=%v err=%v", aead, err)
	}
	ct, err := aead.Encrypt([]byte("hmac-secret-1"))
	if err != nil || !strings.HasPrefix(ct, "v1:") {
		t.Fatalf("expected v1 prefix ciphertext, got ct=%q err=%v", ct, err)
	}
	pt, err := aead.Decrypt(ct)
	if err != nil || string(pt) != "hmac-secret-1" {
		t.Fatalf("Decrypt failed: pt=%q err=%v", pt, err)
	}

	// 3. 非 v1 多版本且未指定 currentVersion 时按字典序确定性选取最小版本
	aeadSorted, err := crypto.NewVersionedAEADFromMap("", map[string]string{
		"k2": rawKey,
		"k1": hexKey,
	}, "")
	if err != nil || aeadSorted == nil {
		t.Fatalf("NewVersionedAEADFromMap sorted failed: %v", err)
	}
	ctSorted, err := aeadSorted.Encrypt([]byte("hello"))
	if err != nil || !strings.HasPrefix(ctSorted, "k1:") {
		t.Fatalf("expected k1 prefix ciphertext, got ct=%q err=%v", ctSorted, err)
	}

	// 4. rawKeys 为空时回退环境变量
	t.Setenv("TEST_PAYIN_CRED_KEY_V1", hexKey)
	aeadEnv, err := crypto.NewVersionedAEADFromMap("", nil, "TEST_PAYIN_CRED_KEY_V1")
	if err != nil || aeadEnv == nil {
		t.Fatalf("NewVersionedAEADFromMap env fallback failed: aead=%v err=%v", aeadEnv, err)
	}
	ctEnv, err := aeadEnv.Encrypt([]byte("env-secret"))
	if err != nil || !strings.HasPrefix(ctEnv, "v1:") {
		t.Fatalf("expected v1 prefix from env, got ct=%q err=%v", ctEnv, err)
	}

	// 5. 非法长度密钥返回 ErrInvalidKey
	if _, err := crypto.NewVersionedAEADFromMap("v1", map[string]string{"v1": "too-short"}, ""); !errors.Is(err, crypto.ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey, got %v", err)
	}
}
