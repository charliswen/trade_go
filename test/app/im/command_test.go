package im_test

import (
	"strconv"
	"testing"
	"time"

	"trade_go/app/im/command"
)

// TestParseCommands 验证英文斜杠指令、Telegram @bot 后缀及中文别名均能正确解析目标单号与附加说明。
func TestParseCommands(t *testing.T) {
	cases := []struct {
		raw      string
		wantType string
		wantTgt  string
		wantArg  string
	}{
		{"/balance brl", command.CmdBalanceQuery, "BRL", ""},
		{"/balance@payops_bot usd", command.CmdBalanceQuery, "USD", ""},
		{"查余额", command.CmdBalanceQuery, "", ""},
		{"/order PI20260001", command.CmdOrderQuery, "PI20260001", ""},
		{"查单 PO20260002", command.CmdOrderQuery, "PO20260002", ""},
		{"/approve CF20260001 confirmed by finance", command.CmdPayoutApprove, "CF20260001", "confirmed by finance"},
		{"通过 CF20260002 财务已核实", command.CmdPayoutApprove, "CF20260002", "财务已核实"},
		{"/reject CF20260003 suspect duplicate", command.CmdPayoutReject, "CF20260003", "suspect duplicate"},
		{"拒绝 CF20260004 风险拦截", command.CmdPayoutReject, "CF20260004", "风险拦截"},
		{"hello world", command.CmdUnknown, "", ""},
		{"", command.CmdUnknown, "", ""},
	}
	for _, tc := range cases {
		got := command.Parse(tc.raw)
		if got.Type != tc.wantType || got.Target != tc.wantTgt || got.ExtraArg != tc.wantArg {
			t.Fatalf("Parse(%q) = %+v, want (%s, %s, %s)", tc.raw, got, tc.wantType, tc.wantTgt, tc.wantArg)
		}
	}
}

// TestIsAuthorizedUser 验证白名单为空默认拒绝，以及 JSON 数组/逗号分隔配置按用户 ID 或 @username 忽略大小写匹配。
func TestIsAuthorizedUser(t *testing.T) {
	if command.IsAuthorizedUser("", "1001", "alice") {
		t.Fatalf("empty allowlist must deny by default")
	}
	if !command.IsAuthorizedUser(`["1001", "@FinanceLead"]`, "1001", "bob") {
		t.Fatalf("expected match by userID")
	}
	if !command.IsAuthorizedUser(`["1001", "@FinanceLead"]`, "9999", "financelead") {
		t.Fatalf("expected match by username without @")
	}
	if !command.IsAuthorizedUser("2001, ops_admin", "2001", "") {
		t.Fatalf("expected match for comma-separated fallback")
	}
	if command.IsAuthorizedUser(`["1001", "@FinanceLead"]`, "2002", "charlie") {
		t.Fatalf("unexpected authorization for unlisted user")
	}
}

// TestRenderTemplate 验证多语言模板变量替换，以及模板语法错误时安全回退原文不 panic。
func TestRenderTemplate(t *testing.T) {
	got := command.RenderTemplate("Order {{.order_no}} amount {{.amount}} {{.currency}}", map[string]any{
		"order_no": "PO123",
		"amount":   "500.00",
		"currency": "BRL",
	})
	want := "Order PO123 amount 500.00 BRL"
	if got != want {
		t.Fatalf("RenderTemplate = %q, want %q", got, want)
	}

	broken := "Order {{.order_no"
	if res := command.RenderTemplate(broken, map[string]any{"order_no": "PO123"}); res != broken {
		t.Fatalf("broken template should fallback to raw text, got %q", res)
	}
}

// TestInboundWebhookSignatureAndParsing 验证 Telegram / Lark / Slack / Custom 入站验签（含防重放与空密钥 fail-closed）及平台 JSON 报文解析。
func TestInboundWebhookSignatureAndParsing(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	ts := strconv.FormatInt(now.Unix(), 10)
	expiredTs := strconv.FormatInt(now.Add(-10*time.Minute).Unix(), 10)
	secret := "im-inbound-secret-token-2026"

	// 1. Telegram Secret Token + message/callback_query 解析
	tgBody := []byte(`{"update_id":1,"message":{"message_id":42,"chat":{"id":-100123},"from":{"id":777,"username":"ops_lead"},"text":"/approve CF001 ok"}}`)
	if err := command.VerifyInboundSignature(command.PlatformTelegram, secret, map[string]string{
		command.HeaderTelegramSecretToken: secret,
	}, tgBody, now); err != nil {
		t.Fatalf("valid telegram token should pass: %v", err)
	}
	if err := command.VerifyInboundSignature(command.PlatformTelegram, secret, nil, tgBody, now); err == nil {
		t.Fatal("missing telegram token must fail")
	}
	if err := command.VerifyInboundSignature(command.PlatformTelegram, "", map[string]string{
		command.HeaderTelegramSecretToken: secret,
	}, tgBody, now); err == nil {
		t.Fatal("empty configured secret must fail-closed")
	}
	tgEvt, err := command.ParseInboundPayload(command.PlatformTelegram, tgBody)
	if err != nil || tgEvt.ExternalChatID != "-100123" || tgEvt.ExternalMsgID != "42" || tgEvt.SenderUsername != "ops_lead" || tgEvt.RawText != "/approve CF001 ok" {
		t.Fatalf("unexpected telegram parsed event: evt=%+v err=%v", tgEvt, err)
	}

	// 2. Lark Event 2.0 验签与解析
	larkBody := []byte(`{"header":{"event_id":"ev_1"},"event":{"sender":{"sender_id":{"open_id":"ou_1","user_id":"u_lark_1"}},"message":{"message_id":"om_99","chat_id":"oc_group_1","content":"{\"text\":\"/balance BRL\"}"}}}`)
	nonce := "nonce-abc"
	larkSig := command.SignLarkWebhook(secret, ts, nonce, larkBody)
	if err := command.VerifyInboundSignature(command.PlatformLark, secret, map[string]string{
		command.HeaderLarkTimestamp: ts,
		command.HeaderLarkNonce:     nonce,
		command.HeaderLarkSignature: larkSig,
	}, larkBody, now); err != nil {
		t.Fatalf("valid lark signature should pass: %v", err)
	}
	if err := command.VerifyInboundSignature(command.PlatformLark, secret, map[string]string{
		command.HeaderLarkTimestamp: expiredTs,
		command.HeaderLarkNonce:     nonce,
		command.HeaderLarkSignature: command.SignLarkWebhook(secret, expiredTs, nonce, larkBody),
	}, larkBody, now); err == nil {
		t.Fatal("expired lark signature must fail")
	}
	larkEvt, err := command.ParseInboundPayload(command.PlatformLark, larkBody)
	if err != nil || larkEvt.ExternalChatID != "oc_group_1" || larkEvt.ExternalMsgID != "om_99" || larkEvt.RawText != "/balance BRL" {
		t.Fatalf("unexpected lark parsed event: evt=%+v err=%v", larkEvt, err)
	}

	// 3. Slack Events API 验签与解析
	slackBody := []byte(`{"event_id":"Ev01","event":{"channel":"C12345","user":"U999","text":"/order PI001","ts":"170000.1"}}`)
	slackSig := command.SignSlackWebhook(secret, ts, slackBody)
	if err := command.VerifyInboundSignature(command.PlatformSlack, secret, map[string]string{
		command.HeaderSlackTimestamp: ts,
		command.HeaderSlackSignature: slackSig,
	}, slackBody, now); err != nil {
		t.Fatalf("valid slack signature should pass: %v", err)
	}
	if err := command.VerifyInboundSignature(command.PlatformSlack, secret, map[string]string{
		command.HeaderSlackTimestamp: ts,
		command.HeaderSlackSignature: slackSig,
	}, []byte(`{"tampered":true}`), now); err == nil {
		t.Fatal("tampered slack payload must fail")
	}
	slackEvt, err := command.ParseInboundPayload(command.PlatformSlack, slackBody)
	if err != nil || slackEvt.ExternalChatID != "C12345" || slackEvt.SenderUserID != "U999" || slackEvt.RawText != "/order PI001" {
		t.Fatalf("unexpected slack parsed event: evt=%+v err=%v", slackEvt, err)
	}

	// 4. Custom Webhook 验签与解析
	customBody := []byte(`{"chat_id":"-10099","msg_id":"m1","sender_user_id":"u1","sender_username":"ops_chief","text":"/balance USD"}`)
	customSig := command.SignCustomWebhook(secret, ts, customBody)
	if err := command.VerifyInboundSignature(command.PlatformCustom, secret, map[string]string{
		command.HeaderCustomTimestamp: ts,
		command.HeaderCustomSignature: customSig,
	}, customBody, now); err != nil {
		t.Fatalf("valid custom signature should pass: %v", err)
	}
	customEvt, err := command.ParseInboundPayload(command.PlatformCustom, customBody)
	if err != nil || customEvt.ExternalChatID != "-10099" || customEvt.ExternalMsgID != "m1" || customEvt.RawText != "/balance USD" {
		t.Fatalf("unexpected custom parsed event: evt=%+v err=%v", customEvt, err)
	}
}
