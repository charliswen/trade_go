package adapter

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/charliswen/trade_go/pkg/httpx"
)

// MergedConfigs 合并 AccountCredentials 中的非敏感扩展配置（ExtraConfig）与解密后的敏感凭据（ConfigJSON）。
// 合并优先级：ConfigJSON 覆盖 ExtraConfig 同名键，保证密钥与显式配置生效。
func (c AccountCredentials) MergedConfigs() map[string]any {
	out := make(map[string]any, len(c.ExtraConfig)+4)
	for k, v := range c.ExtraConfig {
		out[k] = v
	}
	if len(c.ConfigJSON) > 0 {
		if m, err := httpx.DecodeJSONMap(c.ConfigJSON); err == nil {
			for k, v := range m {
				out[k] = v
			}
		}
	}
	return out
}

// GetConfig 按键名读取通道配置项字符串值（对标 trade 的 get_channel_config），自动兼容 ConfigJSON 与 ExtraConfig。
func (c AccountCredentials) GetConfig(key string) string {
	merged := c.MergedConfigs()
	v, ok := merged[key]
	if !ok || v == nil {
		return ""
	}
	switch tv := v.(type) {
	case string:
		return strings.TrimSpace(tv)
	case json.Number:
		return tv.String()
	default:
		return strings.TrimSpace(fmt.Sprint(tv))
	}
}

// GetConfigBool 按键名读取布尔型通道配置项，未配置或无法解析时返回 defaultVal。
func (c AccountCredentials) GetConfigBool(key string, defaultVal bool) bool {
	merged := c.MergedConfigs()
	v, ok := merged[key]
	if !ok || v == nil {
		return defaultVal
	}
	switch tv := v.(type) {
	case bool:
		return tv
	case string:
		if b, err := strconv.ParseBool(strings.TrimSpace(tv)); err == nil {
			return b
		}
	case json.Number:
		if i, err := tv.Int64(); err == nil {
			return i != 0
		}
	}
	return defaultVal
}

// GetConfigInt64 按键名读取整型通道配置项，未配置或无法解析时返回 defaultVal。
func (c AccountCredentials) GetConfigInt64(key string, defaultVal int64) int64 {
	merged := c.MergedConfigs()
	v, ok := merged[key]
	if !ok || v == nil {
		return defaultVal
	}
	switch tv := v.(type) {
	case json.Number:
		if i, err := tv.Int64(); err == nil {
			return i
		}
	case string:
		if i, err := strconv.ParseInt(strings.TrimSpace(tv), 10, 64); err == nil {
			return i
		}
	case int:
		return int64(tv)
	case int64:
		return tv
	}
	return defaultVal
}

// ValidateAndSplitConfig 依据通道自声明的 ConfigSchema 校验运营后台提交的配置项，
// 自动过滤未声明的非法键，并将 Secret=true 的敏感字段拆入 secretJSON（加密落 credentials_ciphertext），
// 其余非敏感字段拆入 extraJSON（落 extra_config）。
// 当仅通过单账号接口写入、未传入业务勾选分组时，仅强制校验 common（或未分组）字段的 Required。
func ValidateAndSplitConfig(schema []ConfigFieldSpec, input map[string]any) (secretJSON []byte, extraJSON []byte, err error) {
	return ValidateAndSplitConfigForGroups(schema, input, nil)
}

// ValidateAndSplitConfigForGroups 按激活的业务分组（common / payin / payout）校验并拆分通道配置项：
//   - Group 为空或 ConfigGroupCommon 的必填项始终校验；
//   - Group 为 ConfigGroupPayin / ConfigGroupPayout 的必填项仅在 activeGroups 显式包含该分组时强制校验；
//   - 非激活分组下用户主动填写的合法值仍会保留落库，方便分阶段开启业务。
func ValidateAndSplitConfigForGroups(schema []ConfigFieldSpec, input map[string]any, activeGroups map[ConfigGroup]bool) (secretJSON []byte, extraJSON []byte, err error) {
	secretMap := make(map[string]any)
	extraMap := make(map[string]any)

	for _, field := range schema {
		key := strings.TrimSpace(field.Key)
		if key == "" {
			continue
		}
		grp := field.Group
		if grp == "" {
			grp = ConfigGroupCommon
		}
		enforceRequired := field.Required && (grp == ConfigGroupCommon || (len(activeGroups) > 0 && activeGroups[grp]))

		var rawVal any
		var exists bool
		if input != nil {
			rawVal, exists = input[key]
		}
		if !exists || isEmptyConfigValue(rawVal) {
			if field.DefaultValue != "" {
				rawVal = parseDefaultFieldValue(field.FieldType, field.DefaultValue)
			} else if enforceRequired {
				label := field.Name
				if label == "" {
					label = key
				}
				return nil, nil, fmt.Errorf("%w: missing required channel config %q (%s, group=%s)", ErrInvalidCredentials, key, label, grp)
			} else {
				continue
			}
		}

		// 按字段声明类型做规范化与合法性校验（兼容前端表单以字符串传递 int / bool / json）
		switch field.FieldType {
		case FieldTypeInt:
			normalized, nErr := normalizeIntValue(rawVal)
			if nErr != nil {
				return nil, nil, fmt.Errorf("%w: invalid integer for config %q: %v", ErrInvalidCredentials, key, nErr)
			}
			rawVal = normalized
		case FieldTypeBool:
			normalized, nErr := normalizeBoolValue(rawVal)
			if nErr != nil {
				return nil, nil, fmt.Errorf("%w: invalid bool for config %q: %v", ErrInvalidCredentials, key, nErr)
			}
			rawVal = normalized
		case FieldTypeJSON:
			if s, ok := rawVal.(string); ok {
				trimmed := strings.TrimSpace(s)
				if trimmed != "" {
					var parsed any
					if jErr := json.Unmarshal([]byte(trimmed), &parsed); jErr != nil {
						return nil, nil, fmt.Errorf("%w: invalid json for config %q: %v", ErrInvalidCredentials, key, jErr)
					}
					rawVal = parsed
				}
			}
		}

		if field.Secret {
			secretMap[key] = rawVal
		} else {
			extraMap[key] = rawVal
		}
	}

	if len(secretMap) > 0 {
		secretJSON, err = json.Marshal(secretMap)
		if err != nil {
			return nil, nil, fmt.Errorf("adapter: marshal secret config: %w", err)
		}
	} else {
		secretJSON = []byte("{}")
	}

	if len(extraMap) > 0 {
		extraJSON, err = json.Marshal(extraMap)
		if err != nil {
			return nil, nil, fmt.Errorf("adapter: marshal extra config: %w", err)
		}
	} else {
		extraJSON = []byte("{}")
	}
	return secretJSON, extraJSON, nil
}

// MergeConfigMaps 将已有配置（如解密后的历史密钥与扩展项）与本次提交的新配置合并：
// 本次提交的非空字段覆盖旧值，留空的敏感字段自动保留历史值，避免运营调整限额/方式时反复重填密钥。
func MergeConfigMaps(existingSecret, existingExtra, incoming map[string]any) map[string]any {
	merged := make(map[string]any, len(existingSecret)+len(existingExtra)+len(incoming))
	for k, v := range existingExtra {
		if !isEmptyConfigValue(v) {
			merged[k] = v
		}
	}
	for k, v := range existingSecret {
		if !isEmptyConfigValue(v) {
			merged[k] = v
		}
	}
	for k, v := range incoming {
		if !isEmptyConfigValue(v) {
			merged[k] = v
		}
	}
	return merged
}

func isEmptyConfigValue(v any) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s) == ""
	}
	return false
}

func normalizeIntValue(v any) (int64, error) {
	switch tv := v.(type) {
	case int:
		return int64(tv), nil
	case int32:
		return int64(tv), nil
	case int64:
		return tv, nil
	case json.Number:
		return tv.Int64()
	case string:
		return strconv.ParseInt(strings.TrimSpace(tv), 10, 64)
	default:
		return 0, fmt.Errorf("unexpected type %T", v)
	}
}

func normalizeBoolValue(v any) (bool, error) {
	switch tv := v.(type) {
	case bool:
		return tv, nil
	case int:
		return tv != 0, nil
	case int64:
		return tv != 0, nil
	case json.Number:
		i, err := tv.Int64()
		if err != nil {
			return false, err
		}
		return i != 0, nil
	case string:
		return strconv.ParseBool(strings.TrimSpace(tv))
	default:
		return false, fmt.Errorf("unexpected type %T", v)
	}
}

func parseDefaultFieldValue(ft ConfigFieldType, def string) any {
	switch ft {
	case FieldTypeBool:
		if b, err := strconv.ParseBool(strings.TrimSpace(def)); err == nil {
			return b
		}
	case FieldTypeInt:
		if i, err := strconv.ParseInt(strings.TrimSpace(def), 10, 64); err == nil {
			return i
		}
	case FieldTypeJSON:
		var parsed any
		if err := json.Unmarshal([]byte(def), &parsed); err == nil {
			return parsed
		}
	}
	return def
}
