package statemachine

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// IsAllowedApprover 校验审批人是否命中二次确认单允许的审批人白名单（allowed_approvers）。
// 当 allowedApprovers 为空（未限定特定审批人）时默认放行；非空时支持 JSON 数组或逗号/分号分隔列表，
// 按 confirmedBy（忽略大小写及前导 @）或非零 operatorID 精确匹配。
func IsAllowedApprover(allowedApprovers, confirmedBy string, operatorID uint64) bool {
	trimmed := strings.TrimSpace(allowedApprovers)
	if trimmed == "" {
		return true
	}

	var list []string
	if strings.HasPrefix(trimmed, "[") {
		_ = json.Unmarshal([]byte(trimmed), &list)
	}
	if len(list) == 0 {
		for _, part := range strings.FieldsFunc(trimmed, func(r rune) bool {
			return r == ',' || r == ';' || r == '\n'
		}) {
			if p := strings.TrimSpace(part); p != "" {
				list = append(list, p)
			}
		}
	}
	if len(list) == 0 {
		return true
	}

	normBy := normalizeApproverToken(confirmedBy)
	opStr := ""
	if operatorID > 0 {
		opStr = strconv.FormatUint(operatorID, 10)
	}
	for _, entry := range list {
		normEntry := normalizeApproverToken(entry)
		if normEntry == "" {
			continue
		}
		if normBy != "" && normEntry == normBy {
			return true
		}
		if opStr != "" && normEntry == opStr {
			return true
		}
	}
	return false
}

// IsConfirmExpired 判断二次确认单是否已超过截止时间（UTC）。
func IsConfirmExpired(expireAt time.Time, hasExpire bool, now time.Time) bool {
	if !hasExpire || expireAt.IsZero() {
		return false
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return now.UTC().After(expireAt.UTC())
}

func normalizeApproverToken(s string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "@"))
}
