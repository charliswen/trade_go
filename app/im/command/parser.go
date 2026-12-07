// Package command 提供 IM 群双向指令解析、白名单鉴权与多语言模板渲染纯领域逻辑（零外部 I/O）。
package command

import (
	"bytes"
	"encoding/json"
	"strings"
	"text/template"
)

// 标准 IM 指令类型常量（与 t_im_command_log.command_type 枚举一致）。
const (
	CmdBalanceQuery  = "BALANCE_QUERY"  // /balance [CURRENCY]
	CmdOrderQuery    = "ORDER_QUERY"    // /order <PI...|PO...>
	CmdPayoutApprove = "PAYOUT_APPROVE" // /approve <CF...|PO...> [remark]
	CmdPayoutReject  = "PAYOUT_REJECT"  // /reject <CF...|PO...> [reason]
	CmdUnknown       = "UNKNOWN"
)

// Parsed 表示解析后的群指令结构。
type Parsed struct {
	Type     string // 标准指令类型
	Target   string // 目标单号或币种（如 BRL / PI... / PO... / CF...）
	ExtraArg string // 附言或拒绝原因
}

// Parse 解析群内输入文本（兼容 Telegram @bot 后缀，如 /balance@ops_bot BRL）。
func Parse(rawText string) Parsed {
	trimmed := strings.TrimSpace(rawText)
	if trimmed == "" {
		return Parsed{Type: CmdUnknown}
	}
	parts := strings.Fields(trimmed)
	if len(parts) == 0 {
		return Parsed{Type: CmdUnknown}
	}
	verb := strings.ToLower(parts[0])
	if idx := strings.IndexByte(verb, '@'); idx > 0 {
		verb = verb[:idx]
	}

	switch verb {
	case "/balance", "/bal", "查余额":
		cur := ""
		if len(parts) >= 2 {
			cur = strings.ToUpper(parts[1])
		}
		return Parsed{Type: CmdBalanceQuery, Target: cur}
	case "/order", "/query", "查单":
		ref := ""
		if len(parts) >= 2 {
			ref = strings.TrimSpace(parts[1])
		}
		return Parsed{Type: CmdOrderQuery, Target: ref}
	case "/approve", "/ok", "通过":
		ref, extra := "", ""
		if len(parts) >= 2 {
			ref = strings.TrimSpace(parts[1])
		}
		if len(parts) >= 3 {
			extra = strings.Join(parts[2:], " ")
		}
		return Parsed{Type: CmdPayoutApprove, Target: ref, ExtraArg: extra}
	case "/reject", "/deny", "拒绝":
		ref, extra := "", ""
		if len(parts) >= 2 {
			ref = strings.TrimSpace(parts[1])
		}
		if len(parts) >= 3 {
			extra = strings.Join(parts[2:], " ")
		}
		return Parsed{Type: CmdPayoutReject, Target: ref, ExtraArg: extra}
	default:
		return Parsed{Type: CmdUnknown}
	}
}

// IsAuthorizedUser 检查发送人 ID 或用户名是否命中群配置 authorized_users JSON 数组白名单。
// 若白名单为空则默认拒绝高危审批，保证最小权限原则。
func IsAuthorizedUser(authorizedJSON, userID, username string) bool {
	trimmed := strings.TrimSpace(authorizedJSON)
	if trimmed == "" {
		return false
	}
	var allowed []string
	if err := json.Unmarshal([]byte(trimmed), &allowed); err != nil {
		// 兼容逗号分隔配置
		for _, s := range strings.Split(trimmed, ",") {
			if v := strings.TrimSpace(s); v != "" {
				allowed = append(allowed, v)
			}
		}
	}
	uid := strings.TrimSpace(userID)
	uname := strings.TrimPrefix(strings.TrimSpace(username), "@")
	for _, a := range allowed {
		norm := strings.TrimPrefix(strings.TrimSpace(a), "@")
		if norm == "" {
			continue
		}
		if (uid != "" && strings.EqualFold(norm, uid)) || (uname != "" && strings.EqualFold(norm, uname)) {
			return true
		}
	}
	return false
}

// RenderTemplate 使用 Go text/template 渲染多语言告警标题或正文模板；模板语法非法时安全回退原文。
func RenderTemplate(tplText string, vars map[string]any) string {
	if strings.TrimSpace(tplText) == "" || len(vars) == 0 {
		return tplText
	}
	t, err := template.New("im").Option("missingkey=zero").Parse(tplText)
	if err != nil {
		return tplText
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, vars); err != nil {
		return tplText
	}
	return buf.String()
}
