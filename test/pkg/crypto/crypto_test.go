package crypto_test

import (
	"bytes"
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
