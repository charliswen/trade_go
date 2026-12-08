package im_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"trade_go/app/im/command"
	"trade_go/pkg/crypto"
)

// TestDeliverTelegramAndTokenMasking 验证 Telegram Bot API 文本拼装、AEAD Token 加解密闭环、
// message_id 解析以及网络/HTTP 异常场景下的 Token 脱敏保护。
func TestDeliverTelegramAndTokenMasking(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	aead, err := crypto.NewVersionedAEAD("v1", map[string][]byte{"v1": key})
	if err != nil {
		t.Fatalf("NewVersionedAEAD failed: %v", err)
	}
	rawToken := "9988776655:AAFakesecretTokenXYZ_123456"
	cipherText, err := aead.Encrypt([]byte(rawToken))
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	decrypted, err := aead.Decrypt(cipherText)
	if err != nil || string(decrypted) != rawToken {
		t.Fatalf("Decrypt mismatch: %q, err=%v", string(decrypted), err)
	}

	var gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		if strings.Contains(r.URL.Path, "failcase") {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized for token 111222:failcaseSecretABC"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":420987}}`))
	}))
	defer srv.Close()

	msgID, err := command.DeliverTelegram(
		context.Background(),
		srv.Client(),
		srv.URL,
		string(decrypted),
		"-1001234567890",
		"系统维护通知",
		"今晚 02:00 UTC 进行通道例行维护",
	)
	if err != nil {
		t.Fatalf("DeliverTelegram success case failed: %v", err)
	}
	if msgID != "420987" {
		t.Fatalf("msgID = %q, want %q", msgID, "420987")
	}
	if gotPath != "/bot"+rawToken+"/sendMessage" {
		t.Fatalf("request path = %q, want /bot<token>/sendMessage", gotPath)
	}
	if gotBody["chat_id"] != "-1001234567890" {
		t.Fatalf("chat_id = %v", gotBody["chat_id"])
	}
	if gotBody["text"] != "系统维护通知\n\n今晚 02:00 UTC 进行通道例行维护" {
		t.Fatalf("text = %q", gotBody["text"])
	}

	// 验证 HTTP 错误响应与异常错误文本中绝对不能出现原始 bot token。
	failToken := "111222:failcaseSecretABC"
	_, err = command.DeliverTelegram(
		context.Background(),
		srv.Client(),
		srv.URL,
		failToken,
		"-1001234567890",
		"",
		"hello",
	)
	if err == nil {
		t.Fatal("expected error for failcase token")
	}
	if strings.Contains(err.Error(), failToken) || strings.Contains(err.Error(), rawToken) {
		t.Fatalf("bot token leaked in error message: %q", err.Error())
	}

	// 验证网络层错误 URL 中的 Token 也会被 MaskSecret 替换。
	srv.Close()
	_, netErr := command.DeliverTelegram(
		context.Background(),
		srv.Client(),
		srv.URL,
		rawToken,
		"-1001234567890",
		"",
		"hello",
	)
	if netErr == nil {
		t.Fatal("expected network error after server closed")
	}
	if strings.Contains(netErr.Error(), rawToken) {
		t.Fatalf("bot token leaked in network error: %q", netErr.Error())
	}
}
