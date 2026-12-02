// Package conv 提供安全的基础类型转换、动态 JSON Map 取值（对标 trade 的 get_string/get_int/get_decimal）、
// database/sql 空值包装与指针/切片常用转换工具；所有金额与高精度数值转换严格走 decimal.Decimal，杜绝 float64 精度丢失。
package conv

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/pkg/timex"
)

// ToString 将任意常见标量值安全转换为去首尾空白的字符串；nil 返回空串。
func ToString(v any) string {
	if v == nil {
		return ""
	}
	switch tv := v.(type) {
	case string:
		return strings.TrimSpace(tv)
	case []byte:
		return strings.TrimSpace(string(tv))
	case json.Number:
		return strings.TrimSpace(tv.String())
	case decimal.Decimal:
		return tv.String()
	case fmt.Stringer:
		return strings.TrimSpace(tv.String())
	case int:
		return strconv.Itoa(tv)
	case int8:
		return strconv.FormatInt(int64(tv), 10)
	case int16:
		return strconv.FormatInt(int64(tv), 10)
	case int32:
		return strconv.FormatInt(int64(tv), 10)
	case int64:
		return strconv.FormatInt(tv, 10)
	case uint:
		return strconv.FormatUint(uint64(tv), 10)
	case uint8:
		return strconv.FormatUint(uint64(tv), 10)
	case uint16:
		return strconv.FormatUint(uint64(tv), 10)
	case uint32:
		return strconv.FormatUint(uint64(tv), 10)
	case uint64:
		return strconv.FormatUint(tv, 10)
	case bool:
		return strconv.FormatBool(tv)
	default:
		return strings.TrimSpace(fmt.Sprint(tv))
	}
}

// ToInt64 将任意标量值安全转换为 int64（支持字符串、整数、json.Number）；无法解析时返回 defaultVal。
func ToInt64(v any, defaultVal int64) int64 {
	if v == nil {
		return defaultVal
	}
	switch tv := v.(type) {
	case int:
		return int64(tv)
	case int8:
		return int64(tv)
	case int16:
		return int64(tv)
	case int32:
		return int64(tv)
	case int64:
		return tv
	case uint:
		return int64(tv)
	case uint8:
		return int64(tv)
	case uint16:
		return int64(tv)
	case uint32:
		return int64(tv)
	case uint64:
		return int64(tv)
	case json.Number:
		if i, err := tv.Int64(); err == nil {
			return i
		}
	case string:
		if i, err := strconv.ParseInt(strings.TrimSpace(tv), 10, 64); err == nil {
			return i
		}
	case bool:
		if tv {
			return 1
		}
		return 0
	}
	return defaultVal
}

// ToInt 将任意标量值安全转换为 int；无法解析时返回 defaultVal。
func ToInt(v any, defaultVal int) int {
	return int(ToInt64(v, int64(defaultVal)))
}

// ToBool 将任意标量值安全转换为 bool（兼容 "true"/"false"/"1"/"0"/"yes"/"no" 及整数）；无法解析时返回 defaultVal。
func ToBool(v any, defaultVal bool) bool {
	if v == nil {
		return defaultVal
	}
	switch tv := v.(type) {
	case bool:
		return tv
	case int:
		return tv != 0
	case int32:
		return tv != 0
	case int64:
		return tv != 0
	case json.Number:
		if i, err := tv.Int64(); err == nil {
			return i != 0
		}
	case string:
		switch strings.ToLower(strings.TrimSpace(tv)) {
		case "1", "true", "t", "yes", "y", "on":
			return true
		case "0", "false", "f", "no", "n", "off":
			return false
		}
	}
	return defaultVal
}

// ToDecimal 将任意标量值无损转换为 shopspring/decimal.Decimal（支持 string / json.Number / 整数 / decimal.Decimal）。
func ToDecimal(v any) (decimal.Decimal, error) {
	if v == nil {
		return decimal.Zero, errors.New("conv: nil value cannot convert to decimal")
	}
	switch tv := v.(type) {
	case decimal.Decimal:
		return tv, nil
	case *decimal.Decimal:
		if tv == nil {
			return decimal.Zero, errors.New("conv: nil decimal pointer")
		}
		return *tv, nil
	case json.Number:
		return decimal.NewFromString(strings.TrimSpace(tv.String()))
	case string:
		s := strings.TrimSpace(tv)
		if s == "" {
			return decimal.Zero, errors.New("conv: empty string cannot convert to decimal")
		}
		return decimal.NewFromString(s)
	case int:
		return decimal.NewFromInt(int64(tv)), nil
	case int32:
		return decimal.NewFromInt32(tv), nil
	case int64:
		return decimal.NewFromInt(tv), nil
	case uint64:
		return decimal.NewFromString(strconv.FormatUint(tv, 10))
	default:
		return decimal.NewFromString(ToString(tv))
	}
}

// ToDecimalOrZero 尝试将值转换为 decimal.Decimal，解析失败时安全返回 decimal.Zero。
func ToDecimalOrZero(v any) decimal.Decimal {
	d, err := ToDecimal(v)
	if err != nil {
		return decimal.Zero
	}
	return d
}

// --- 动态 map[string]any 便捷取值（配合 httpx.DecodeJSONMap 解析异构上游报文）---

// MapString 从通用 Map 中安全读取指定键的字符串值。
func MapString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	return ToString(m[key])
}

// MapInt64 从通用 Map 中安全读取指定键的 int64 值。
func MapInt64(m map[string]any, key string, defaultVal int64) int64 {
	if m == nil {
		return defaultVal
	}
	return ToInt64(m[key], defaultVal)
}

// MapBool 从通用 Map 中安全读取指定键的 bool 值。
func MapBool(m map[string]any, key string, defaultVal bool) bool {
	if m == nil {
		return defaultVal
	}
	return ToBool(m[key], defaultVal)
}

// MapDecimal 从通用 Map 中安全读取指定键的 decimal.Decimal 值，缺失或非法时返回零值。
func MapDecimal(m map[string]any, key string) decimal.Decimal {
	if m == nil {
		return decimal.Zero
	}
	return ToDecimalOrZero(m[key])
}

// MapTime 从通用 Map 中按指定时区（为空默认 UTC）解析时间字段，返回可空 UTC 时间指针。
func MapTime(m map[string]any, key, ianaTZ string) *time.Time {
	raw := MapString(m, key)
	if raw == "" {
		return nil
	}
	t, err := timex.ParseInZone(raw, ianaTZ)
	if err != nil {
		return nil
	}
	return &t
}

// --- database/sql 空值、泛型指针与 CSV 切片转换辅助 ---

// NullString 构造 sql.NullString（非空字符串时 Valid=true）。
func NullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

// NullTime 构造 sql.NullTime（非零时间时 Valid=true 且归一化为 UTC）。
func NullTime(t time.Time) sql.NullTime {
	if t.IsZero() {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: t.UTC(), Valid: true}
}

// NullInt64 构造 sql.NullInt64（Valid=true）。
func NullInt64(v int64) sql.NullInt64 {
	return sql.NullInt64{Int64: v, Valid: true}
}

// Ptr 返回任意标量值的指针副本。
func Ptr[T any](v T) *T {
	return &v
}

// ValOr 解引用指针；若为 nil 则返回 defaultVal。
func ValOr[T any](p *T, defaultVal T) T {
	if p == nil {
		return defaultVal
	}
	return *p
}

// CSVToSlice 将逗号/分号/换行分隔的字符串拆分为去空白、去空项、保序去重的字符串切片。
func CSVToSlice(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	normalized := strings.NewReplacer("\r\n", ",", "\n", ",", ";", ",").Replace(raw)
	parts := strings.Split(normalized, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		s := strings.TrimSpace(p)
		if s == "" {
			continue
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// SliceToCSV 将字符串切片过滤空白后以逗号拼接。
func SliceToCSV(items []string) string {
	if len(items) == 0 {
		return ""
	}
	cleaned := make([]string, 0, len(items))
	for _, item := range items {
		if s := strings.TrimSpace(item); s != "" {
			cleaned = append(cleaned, s)
		}
	}
	return strings.Join(cleaned, ",")
}
