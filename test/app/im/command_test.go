package im_test

import (
	"testing"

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
